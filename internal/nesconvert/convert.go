package nesconvert

import (
	"errors"
	"fmt"
	"os"
	"sort"

	"github.com/tonym128/another-nes-go/internal/awbase"
	"github.com/tonym128/another-nes-go/internal/awvm"
	"github.com/tonym128/another-nes-go/internal/colourplan"
	"github.com/tonym128/another-nes-go/internal/nesruntime"
	"github.com/tonym128/another-nes-go/internal/sfx"
)

// cpuHz is the NTSC NES CPU clock (used by the sfx/music timer maths).
const cpuHz = 1789773

// dataBankBase is the CPU address where DIR_BANK, palette blocks, music and
// bitmaps are mapped (MMC5_BANKA, keeping $C000-$DFFF exclusive to 2A03 DPCM).
const dataBankBase = 0xA000

// Convert makes an NES ROM from a data directory: the converted bytecode,
// polygon data, palettes and bitmaps on the awnes 6502 runtime, an MMC5
// board with 64 KB of PRG-RAM and 8 KB of CHR-RAM. Port of tools/awnes.py
// convert(); the log lines mirror the Python's print() output.
func Convert(dataDir, outPath string, cfg *Config, rt nesruntime.Runtime,
	log func(string, ...any)) (*Report, error) {
	tuning := colourplan.DefaultTuning()
	if cfg.Colours != nil {
		tuning = *cfg.Colours
	}
	colourplan.Configure(tuning)
	data, err := awbase.OpenData(dataDir)
	if err != nil {
		return nil, err
	}
	parts := defaultPartsMap()
	if cfg.HasParts {
		parts = map[int]awbase.PartRes{}
		for pid, res := range cfg.Parts {
			parts[pid] = awbase.PartRes{PID: pid, Pal: res[0], Code: res[1], Poly: res[2], Poly2: res[3]}
		}
	}
	// keep the parts whose files are there
	type pres struct {
		pid int
		res awbase.PartRes
	}
	present := []pres{}
	presentSet := map[int]awbase.PartRes{}
	for _, pr := range sortedPartRes(parts) {
		ok := true
		for _, r := range []int{pr.Pal, pr.Code, pr.Poly} {
			if _, err := data.Load(r); err != nil {
				log("  part %d left out: %s", pr.PID, err.Error())
				ok = false
				break
			}
		}
		if ok && pr.Poly2 != 0 {
			if _, err := data.Load(pr.Poly2); err != nil {
				log("  part %d left out: %s", pr.PID, err.Error())
				ok = false
			}
		}
		if ok {
			present = append(present, pres{pr.PID, pr})
			presentSet[pr.PID] = pr
		}
	}
	if len(present) == 0 {
		return nil, errors.New("no complete part found")
	}
	first := present[0].pid // present is sorted by pid: min(present)
	if cfg.HasFirstPart {
		first = cfg.FirstPart
	}
	if _, ok := presentSet[first]; !ok {
		return nil, fmt.Errorf("first part %d is not in the data", first)
	}

	rom := NewRom()
	directory := make([]byte, awbase.Bank)
	dpos := 0x110 // free space after the fixed tables
	dput := func(b []byte) (int, error) {
		if dpos+len(b) > awbase.Bank {
			return 0, errors.New("directory bank is full (too many strings?)")
		}
		a := dataBankBase + dpos
		copy(directory[dpos:], b)
		dpos += len(b)
		return a, nil
	}
	// Colour blocks spill into dedicated 8 KB ROM banks once DIR_BANK has
	// less than 3.5 KB headroom.
	type palBank struct {
		num, used int
		buf       []byte
	}
	var palBanks []palBank
	pput := func(b []byte) (int, int, error) {
		if len(presentSet) <= 3 && dpos+len(b) <= awbase.Bank-3500 {
			a, err := dput(b)
			return awbase.DirBank, a, err
		}
		for i := range palBanks {
			if palBanks[i].used+len(b) <= awbase.Bank {
				a := dataBankBase + palBanks[i].used
				copy(palBanks[i].buf[palBanks[i].used:], b)
				palBanks[i].used += len(b)
				return palBanks[i].num, a, nil
			}
		}
		bnum := rom.Next
		rom.Next++
		buf := make([]byte, awbase.Bank)
		for i := range buf {
			buf[i] = 0xFF
		}
		copy(buf, b)
		palBanks = append(palBanks, palBank{bnum, len(b), buf})
		return bnum, dataBankBase, nil
	}

	report := &Report{}
	var prof *awvm.Profile
	if cfg.ColourPlans {
		stringsMap, err := LoadStrings(cfg)
		if err != nil {
			return nil, err
		}
		pcfg := awvm.ProfileCfg{
			Parts: presentSet, FirstPart: first, InitialVars: cfg.InitialVars,
			Strings: stringsMap, ProfileDemo3: cfg.ProfileDemo3, ProfileWalkers: cfg.ProfileWalkers,
			Keys: cfg.Keys, KillVars: cfg.KillVars,
		}
		prof, err = awvm.RunProfile(data, pcfg, cfg.ProfileSeconds, nil, log)
		if err != nil {
			return nil, err
		}
	}
	for _, pr := range present {
		pid, res := pr.pid, pr.res
		idx := pid - 16000
		if idx < 0 || idx >= 16 {
			return nil, fmt.Errorf("part %d is outside 16000-16015", pid)
		}
		bc, err := data.Load(res.Code)
		if err != nil {
			return nil, err
		}
		scan := awbase.ScanBytecode(bc)
		// a VM colour seen under everything: the most used fill, or the
		// first bitmap's main colour
		var common *int
		if len(scan.FillOrder) > 0 {
			best := scan.FillOrder[0]
			for _, c := range scan.FillOrder[1:] {
				if scan.Fills[c] > scan.Fills[best] {
					best = c
				}
			}
			common = &best
		}
		if common == nil {
			for _, r := range sortedScanResources(scan) {
				if r < len(data.Entries) && data.Entries[r].Type == awbase.RTBitmap {
					bd, err := data.Load(r)
					if err != nil {
						return nil, err
					}
					if len(bd) > 0 {
						if mc, ok := BitmapMainColour(bd); ok {
							common = &mc
						}
						break
					}
				}
			}
		}
		palData, err := data.Load(res.Pal)
		if err != nil {
			return nil, err
		}
		pals := awbase.ReadPalettes(palData)
		lut, lut2, nes, mean := PartColours(pals, scan.Palettes, common)
		block, planOf, plans := ColourBlock(pid, pals, lut, lut2, nes, mean, prof,
			scan.TextColour, scan.TextOrder, log, scan.Palettes)
		cb := rom.Place(fmt.Sprintf("res:%d", res.Code), bc)
		polyData, err := data.Load(res.Poly)
		if err != nil {
			return nil, err
		}
		pb := rom.Place(fmt.Sprintf("res:%d", res.Poly), polyData)
		p2, poly2Len := 0, 0
		if res.Poly2 != 0 {
			p2Data, err := data.Load(res.Poly2)
			if err != nil {
				return nil, err
			}
			p2 = rom.Place(fmt.Sprintf("res:%d", res.Poly2), p2Data)
			poly2Len = len(p2Data)
		}
		palBank, palAddr, err := pput(block)
		if err != nil {
			return nil, err
		}
		bm := []byte{}
		for _, r := range sortedScanResources(scan) {
			if r < len(data.Entries) && data.Entries[r].Type == awbase.RTBitmap && r < 255 {
				bd, err := data.Load(r)
				if err != nil {
					continue // e.g. Amiga noprotec omits bank05 protection bitmaps
				}
				if len(bd) == 0 {
					continue // empty MEMLIST slot (demo data has one)
				}
				bp, hasBP := -1, false
				if prof != nil {
					if v, ok := prof.Bitmaps.Get(awvm.BMKey{Part: pid, Res: r}); ok {
						bp, hasBP = v, true
					}
				}
				if hasBP {
					if _, ok := plans[bp]; !ok {
						hasBP = false
					}
				}
				var conv []byte
				if hasBP {
					pl := plans[bp]
					var off Offer
					for k := 0; k < 4; k++ {
						off[k] = make([]OfferEntry, 4)
						for i := 0; i < 4; i++ {
							if pl.Slot[k][i] < 16 {
								off[k][i] = OfferEntry{i, pals[bp][pl.Slot[k][i]]}
							} else {
								off[k][i] = OfferEntry{i, awbase.RGB{0, 0, 0}}
							}
						}
					}
					// a bitmap drawn under a planned palette is dithered
					// against that palette's own colours, not the part mean
					conv, err = ConvertBitmap(bd, lut, pals[bp], &off)
				} else {
					conv, err = ConvertBitmap(bd, lut, mean, nil)
				}
				if err != nil {
					return nil, err
				}
				key := fmt.Sprintf("bmp:%d:", r)
				if hasBP {
					key += fmt.Sprintf("%d", bp)
				} else {
					key += "lut:"
					for _, v := range lut {
						key += fmt.Sprintf(",%d", v)
					}
				}
				b := rom.Place(key, conv)
				bm = append(bm, byte(r), byte(b))
			}
		}
		bmAddr, err := dput(append(bm, 0xFF))
		if err != nil {
			return nil, err
		}
		e := 0x10 + idx*8
		directory[e] = byte(cb)
		directory[e+1] = byte(pb)
		directory[e+2] = byte(p2)
		directory[e+3] = byte(palBank)
		directory[e+4] = byte(palAddr & 0xFF)
		directory[e+5] = byte(palAddr >> 8)
		directory[e+6] = byte(bmAddr & 0xFF)
		directory[e+7] = byte(bmAddr >> 8)
		planSet := map[int]bool{}
		for _, v := range planOf {
			planSet[v] = true
		}
		rep := PartReport{
			Pid: pid, ColourPlans: len(planSet), Bytecode: len(bc),
			Polygons: len(polyData), Polygons2: poly2Len, Bitmaps: len(bm) / 2,
			SoundsIgnored: scan.Sounds, MusicIgnored: scan.Music,
			UnreadableAt: firstN(scan.Bad, 4), Lut: lut,
		}
		report.Parts = append(report.Parts, rep)
		log("  part %d: bytecode %d B, polygons %d B, polygons2 %d B, %d bitmaps, lut %s",
			pid, len(bc), len(polyData), rep.Polygons2, len(bm)/2, lutRepr(lut))
		if scan.Sounds != 0 || scan.Music != 0 {
			log("    %d sound and %d music calls: synthesised pulse/triangle sfx and square-wave music",
				scan.Sounds, scan.Music)
		}
		if len(scan.Bad) > 0 {
			log("    warning: bytecode not decodable at %s", hexList(firstN(scan.Bad, 4)))
		}
	}

	// music, sound effects and strings referenced by present parts
	modsSet, sfxSet, strSet := map[int]bool{}, map[int]bool{}, map[int]bool{}
	for _, pr := range present {
		code, err := data.Load(pr.res.Code)
		if err != nil {
			return nil, err
		}
		sc := awbase.ScanBytecode(code)
		for m := range sc.Modules {
			modsSet[m] = true
		}
		for s := range sc.SoundRes {
			sfxSet[s] = true
		}
		for s := range sc.Strings {
			strSet[s] = true
		}
	}
	var mtab, musBank []byte // musBank: as long as what the modules take of bank musFirst
	musFirst := 0
	for _, r := range sortedKeys(modsSet) {
		if r < len(data.Entries) && data.Entries[r].Type == awbase.RTMusic {
			mod, err := data.Load(r)
			if err != nil {
				return nil, err
			}
			if len(mod) > 0 {
				block, err := ConvertMusic(mod, 0xA000)
				if err != nil {
					return nil, err
				}
				if len(block) > 0 {
					// short modules share a bank, each from a new page
					page, pages := len(musBank)/256, (len(block)+255)/256
					if page+pages > awbase.Bank/256 {
						musBank, page = nil, 0
					}
					if page == 0 {
						musFirst = rom.Place(fmt.Sprintf("mus:%d", r), block)
					} else if block, err = ConvertMusic(mod, 0xA000+page*256); err != nil {
						return nil, err
					}
					copy(rom.Banks[musFirst][page*256:], block)
					musBank = append(musBank, make([]byte, pages*256)...)
					mtab = append(mtab, byte(r), byte(page), byte(musFirst))
					log("  music %d: %d orders, %d bytes as square-wave notes", r, block[0], len(block))
				}
			}
		}
	}
	musAddr, err := dput(append(mtab, 0xFF, 0xFF))
	if err != nil {
		return nil, err
	}

	stab := []byte{}
	nScripted, scTotal := 0, 0
	scCache := map[string]int{}
	var own map[int]sfx.Patch
	if cfg.PatchFile != "" {
		raw, err := os.ReadFile(cfg.PatchFile)
		if err == nil {
			own, err = sfx.ParsePatches(raw)
		}
		if err != nil {
			return nil, fmt.Errorf("sound_patches %s: %w", cfg.PatchFile, err)
		}
	}
	for _, r := range sortedKeys(sfxSet) {
		if 0 <= r && r < 255 && r < len(data.Entries) && data.Entries[r].Type == awbase.RTSound {
			raw, err := data.Load(r)
			if err != nil {
				continue
			}
			mode, script, ok := sfx.BuildScript(r, raw)
			ok = ok && cfg.SoundPatches
			if p, has := own[r]; has {
				mode, script, ok = p.Mode, p.Script, true
			}
			if ok {
				key := string(script)
				scAddr, has := scCache[key]
				if !has {
					a, err := dput(script)
					if err != nil {
						return nil, err
					}
					scAddr = a
					scCache[key] = a
					scTotal += len(script)
				}
				stab = append(stab, byte(r), 0, mode, byte(scAddr&0xFF), byte(scAddr>>8))
				nScripted++
			} else {
				desc, ok := sfx.ConvertSound(raw)
				if ok {
					stab = append(stab, byte(r))
					stab = append(stab, desc...)
				}
			}
		}
	}
	sfxAddr, err := dput(append(stab, 0xFF))
	if err != nil {
		return nil, err
	}
	if len(stab) > 0 {
		log("  sound effects: %d resources analysed (%d multi-voice, %d B table + %d B scripts)",
			len(stab)/5, nScripted, len(stab)+1, scTotal)
	}

	// strings (only pack strings referenced by present parts to keep
	// DIR_BANK roomy)
	allStrings, err := LoadStrings(cfg)
	if err != nil {
		return nil, err
	}
	stringsMap := allStrings
	if len(strSet) > 0 {
		stringsMap = map[int]string{}
		for k, v := range allStrings {
			if strSet[k] {
				stringsMap[k] = v
			}
		}
	}
	var tab []byte
	for _, sid := range sortedKeys(stringsMap) {
		a, err := dput(append(asciiReplace(stringsMap[sid]), 0))
		if err != nil {
			return nil, err
		}
		tab = append(tab, byte(sid&0xFF), byte(sid>>8), byte(a&0xFF), byte(a>>8))
	}
	tabAddr := dataBankBase + dpos
	if len(tab) > 0 {
		if tabAddr, err = dput(tab); err != nil {
			return nil, err
		}
	}
	inits := []byte{}
	for _, iv := range cfg.InitialVars {
		v := iv.V & 0xFFFF
		inits = append(inits, byte(iv.K), byte(v&0xFF), byte(v>>8))
	}
	initAddr := dataBankBase + dpos
	if len(inits) > 0 {
		if initAddr, err = dput(inits); err != nil {
			return nil, err
		}
	}
	// Optional 2A03 DPCM samples for iconic hero sound effects (packed into
	// spare 8 KB banks up to the 128-bank / 1024 KB MMC5 limit).
	var dpcmEntries []sfx.DPCMEntry
	var dpcmBanks []sfx.DPCMBank
	if cfg.DPCMSFX {
		var dpcmSamples []sfx.DPCMSample
		for _, r := range sortedKeys(sfxSet) {
			if 0 <= r && r < 255 && r < len(data.Entries) && data.Entries[r].Type == awbase.RTSound {
				raw, err := data.Load(r)
				if err != nil {
					continue
				}
				spec, ok := sfx.LookupHeroDPCM(r, raw)
				if !ok {
					continue
				}
				smp, err := sfx.EncodeHeroDPCM(spec, raw)
				if err != nil {
					log("  dpcm 0x%02X skipped: %s", r, err.Error())
					continue
				}
				dpcmSamples = append(dpcmSamples, smp)
			}
		}
		startBank := max(rom.Next, awbase.FirstData)
		maxDPCMBanks := 128 - (startBank + 1) // reserve fixed bank
		if maxDPCMBanks > 0 && len(dpcmSamples) > 0 {
			var skipped int
			dpcmEntries, dpcmBanks, skipped = sfx.PackDPCM(dpcmSamples, startBank, maxDPCMBanks)
			for _, db := range dpcmBanks {
				rom.Banks[db.Num] = db.Buf
			}
			rom.Next = startBank + len(dpcmBanks)
			totalBytes := 0
			for _, e := range dpcmEntries {
				totalBytes += e.Bytes
			}
			log("  DPCM hero SFX: %d samples in %d banks (%d B payload%s)",
				len(dpcmEntries), len(dpcmBanks), totalBytes,
				func() string {
					if skipped > 0 {
						return fmt.Sprintf(", %d skipped for ROM cap", skipped)
					}
					return ""
				}())
			for _, e := range dpcmEntries {
				log("    0x%02X %-30s bank=%2d off=$%04X len=%4d B rate=$%02X (%.0f Hz) flags=$%02X",
					e.Res, e.Name, e.Bank, 0xC000+int(e.Addr64)*64, e.Bytes, e.Rate, sfx.DMCRateHz(e.Rate), e.Flags)
			}
		}
	}
	if cfg.Bake {
		if err := bakeShapes(rom, data, presentSet, cfg.BakeMerge, cfg.BakeExact, prof, log); err != nil {
			return nil, err
		}
	}
	dpcmAddr, err := dput(sfx.BuildDPCMTable(dpcmEntries))
	if err != nil {
		return nil, err
	}
	copy(directory[0:4], "AWNS")
	directory[4] = byte(first - 16000)
	directory[5] = byte(len(inits) / 3)
	awbase.Le16(directory[6:8], initAddr)
	awbase.Le16(directory[8:10], len(stringsMap))
	awbase.Le16(directory[10:12], tabAddr)
	awbase.Le16(directory[12:14], musAddr)
	awbase.Le16(directory[0x90:0x92], sfxAddr)
	awbase.Le16(directory[0xA2:0xA4], dpcmAddr)
	directory[0xA4] = 0xFF
	if p := cfg.SelectPart; p != 0 {
		if _, ok := presentSet[p]; !ok {
			return nil, fmt.Errorf("select_part: part %d is not in the data", p)
		}
		directory[0xA4] = byte(p - 16000)
	}
	directory[0xA5] = byte(cfg.MaxDrops)
	// hold Start to skip: per-part target table at $A092 ($FF none), plus
	// legacy $A00E/$A00F pair
	directory[14] = 0xFF
	directory[15] = 0xFF
	for i := 0x92; i < 0xA2; i++ {
		directory[i] = 0xFF
	}
	skips := map[int]int{}
	if cfg.SkipIntro != nil {
		skips[cfg.SkipIntro.From] = cfg.SkipIntro.To
	}
	for k, v := range cfg.SkipParts {
		skips[k] = v
	}
	for _, frm := range sortedKeys(skips) {
		to := skips[frm]
		for _, p := range [2]int{frm, to} {
			if _, ok := presentSet[p]; !ok {
				return nil, fmt.Errorf("skip_parts: part %d is not in the data", p)
			}
		}
		directory[0x92+(frm-16000)] = byte(to - 16000)
		if directory[14] == 0xFF {
			directory[14] = byte(frm - 16000)
			directory[15] = byte(to - 16000)
		}
	}
	for _, pb := range palBanks {
		rom.Banks[pb.num] = pb.buf
	}
	rom.Banks[awbase.DirBank] = directory

	rom.Banks[awbase.UtilBank] = rt.Util
	rom.Banks[awbase.ExtBank] = rt.Ext
	for k := 0; k < 4; k++ {
		rom.Banks[awbase.UploadBank+k] = rt.Uploads[k]
	}
	usedB := max(rom.Next, awbase.FirstData) + 1 // + the fixed bank
	size := 32
	for size < usedB {
		size *= 2
	}
	if size > 128 {
		return nil, fmt.Errorf("needs %d KB of PRG ROM; the MMC5 maps 1024 KB at most", usedB*8)
	}
	rom.Banks[size-1] = rt.Fixed
	prg := make([]byte, 0, size*awbase.Bank)
	for i := 0; i < size; i++ {
		b, ok := rom.Banks[i]
		if !ok {
			b = make([]byte, awbase.Bank)
			for j := range b {
				b[j] = 0xFF
			}
		}
		prg = append(prg, b...)
	}
	header, err := NesHeader(size)
	if err != nil {
		return nil, err
	}
	out := append(header, prg...)
	if err := os.WriteFile(outPath, out, 0o644); err != nil {
		return nil, err
	}
	report.BanksUsed = usedB
	report.RomKB = size * 8
	report.DataBanks = rom.Next - awbase.FirstData
	report.DPCMSamples = len(dpcmEntries)
	report.DPCMBanks = len(dpcmBanks)
	log("  %d of %d banks used (%d KB ROM), %d data banks",
		usedB, size, size*8, rom.Next-awbase.FirstData)
	return report, nil
}

func defaultPartsMap() map[int]awbase.PartRes {
	m := map[int]awbase.PartRes{}
	for _, pr := range awbase.DefaultParts {
		m[pr.PID] = pr
	}
	return m
}

func sortedPartRes(parts map[int]awbase.PartRes) []awbase.PartRes {
	out := make([]awbase.PartRes, 0, len(parts))
	for _, pr := range parts {
		out = append(out, pr)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PID < out[j].PID })
	return out
}

func sortedScanResources(scan *awbase.ScanOut) []int {
	out := make([]int, 0, len(scan.Resources))
	for r := range scan.Resources {
		out = append(out, r)
	}
	sort.Ints(out)
	return out
}

func sortedKeys[V any](m map[int]V) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

func firstN(xs []int, n int) []int {
	if len(xs) > n {
		xs = xs[:n]
	}
	return xs
}

// asciiReplace is Python's str.encode('ascii', 'replace').
func asciiReplace(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r < 128 {
			out = append(out, byte(r))
		} else {
			out = append(out, '?')
		}
	}
	return out
}
