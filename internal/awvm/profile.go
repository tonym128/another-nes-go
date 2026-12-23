package awvm

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

// ProfileCfg is the parsed config subset the profile run uses (the caller
// parses it: parts, first part, the ordered initial variables, the string
// table and the demo3 flag).
type ProfileCfg struct {
	Parts          map[int]awbase.PartRes
	FirstPart      int
	InitialVars    []IVar
	Strings        map[int]string
	ProfileDemo3   bool
	ProfileWalkers bool
	Keys           []string // recorded input files; they replace every other run
	KillVars       []IVar   // what a recorded death sets
}

// RunProfile plays from the first part with no input for about `seconds` of
// game time (real-time pacing, as the ROM plays it), then, where the data
// has the demo's recorded play (DEMO3.JOY), the water part's gameplay with
// it, then profiles the parts the run never reached and the static rooms
// the bytecode reveals. Port of tools/awvm.py profile.
func RunProfile(data *awbase.Data, cfg ProfileCfg, seconds float64,
	onFrame func(*VM, []byte, int), log func(string, ...any)) (*Profile, error) {
	parts := cfg.Parts
	prof := NewProfile()
	if len(cfg.Keys) > 0 {
		if err := PlayKeys(data, cfg, prof, cfg.Keys, onFrame, log); err != nil {
			return nil, err
		}
		return prof, profileStatic(data, parts, cfg.InitialVars, prof, cfg.Strings, log)
	}
	vm := New(data, parts, cfg.InitialVars, prof, onFrame, cfg.Strings)
	if err := vm.LoadPart(cfg.FirstPart); err != nil {
		return nil, err
	}
	frames := 0
	for vm.Clock < seconds && frames < 200000 {
		ok, err := vm.Frame()
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		frames++
	}
	if log != nil {
		log("  colour profile: %d VM frames, %.0f s played, parts %s",
			frames, vm.Clock, joinParts(prof.PartsSeen))
	}
	if cfg.ProfileDemo3 {
		r, err := PlayDemo3(data, parts, prof, onFrame, 600.0, cfg.Strings)
		if err != nil {
			return nil, err
		}
		if r != nil && log != nil {
			tail := "part did not end"
			if r.Reached {
				tail = fmt.Sprintf("then part %d", r.Part)
			}
			log("  colour profile, recorded play of %d: %d VM frames, %.0f s, %s",
				Water, r.Frames, r.Clock, tail)
		}
	}
	// Profile any parts not reached by the no-input run (later levels &
	// finale): keep running while new palettes keep appearing. Parts with
	// dedicated scripted gameplay walkers (16003–16006) are driven by
	// RunWalkers instead of idling with no input.
	unseen := []int{}
	for _, pid := range sortedPartKeys(parts) {
		if !containsInt(prof.PartsSeen, pid) {
			if cfg.ProfileWalkers && HasInteractiveWalker(pid) {
				continue
			}
			unseen = append(unseen, pid)
		}
	}
	for _, pid := range unseen {
		vm2 := New(data, parts, cfg.InitialVars, prof, onFrame, cfg.Strings)
		if err := vm2.LoadPart(pid); err != nil {
			return nil, err
		}
		lastNew, lastCnt := 0.0, 0
		for i := 0; i < 10000; i++ {
			ok, err := vm2.Frame()
			if err != nil {
				return nil, err
			}
			if !ok || vm2.Part != pid || vm2.Clock >= 180.0 {
				break
			}
			cnt := 0
			for _, key := range prof.Pals.Keys() {
				if key.Part == pid {
					cnt++
				}
			}
			if cnt > lastCnt {
				lastCnt, lastNew = cnt, vm2.Clock
			} else if vm2.Clock >= 35.0 && vm2.Clock-lastNew >= 35.0 {
				break
			}
		}
	}
	if len(unseen) > 0 && log != nil {
		log("  colour profile, extra parts: %s", joinParts(unseen))
	}
	if cfg.ProfileWalkers {
		if _, err := RunWalkers(data, cfg, prof, onFrame, log); err != nil {
			return nil, err
		}
	}
	if err := profileStatic(data, parts, cfg.InitialVars, prof, cfg.Strings, log); err != nil {
		return nil, err
	}
	return prof, nil
}

func joinParts(pids []int) string {
	s := ""
	for i, p := range pids {
		if i > 0 {
			s += ", "
		}
		s += strconv.Itoa(p)
	}
	return s
}

func sortedPartKeys(parts map[int]awbase.PartRes) []int {
	out := make([]int, 0, len(parts))
	for k := range parts {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// recordStaticPage adds pixel and 8x8 tile co-occurrence counts of a
// statically rendered page to prof.stats(pid, pal). Port of
// tools/awvm.py _record_static_page.
func recordStaticPage(prof *Profile, pid, pal int, page []byte, secs float64) {
	st := prof.Stats(pid, pal)
	st.Seconds += secs
	st.Frames++
	for c := 0; c < 16; c++ {
		if n := countBytes(page, byte(c)); n != 0 {
			st.Pix[c] += float64(n) * secs
		}
	}
	for ty := 0; ty < th; ty++ {
		for tx := 0; tx < tw; tx++ {
			var distinct [16]bool
			for j := 0; j < 8; j++ {
				base := (ty*8+j)*w + tx*8
				for k := 0; k < 8; k++ {
					distinct[page[base+k]] = true
				}
			}
			m := 0
			for c := 0; c < 16; c++ {
				if distinct[c] {
					m |= 1 << c
				}
			}
			old, _ := st.Tiles.Get(m)
			st.Tiles.Set(m, old+secs)
		}
	}
}

func distinctBytes(page []byte) int {
	var seen [256]bool
	n := 0
	for _, v := range page {
		if !seen[int(v)] {
			seen[int(v)] = true
			n++
		}
	}
	return n
}

func be16s(b []byte, i int) int { return int(int16(awbase.Be16(b[i : i+2]))) }

// profileStatic walks each part's bytecode from every op_setpal(p),
// rendering the room's static backdrop (fills, bitmaps, literal shapes and
// text), linking bitmaps to their palette and propagating fade/flash
// chains, so palettes and bitmaps the live runs never reach still get a
// plan. Port of tools/awvm.py _profile_static.
func profileStatic(data *awbase.Data, parts map[int]awbase.PartRes, ivars []IVar,
	prof *Profile, strings map[int]string, log func(string, ...any)) error {
	totalPal, totalBM := 0, 0
	for _, pid := range sortedPartKeys(parts) {
		pr := parts[pid]
		bc, err := data.Load(pr.Code)
		if err != nil {
			return err
		}
		palData, err := data.Load(pr.Pal)
		if err != nil {
			return err
		}
		pals := awbase.ReadPalettes(palData)
		sc := awbase.ScanBytecode(bc)
		used := sc.Palettes
		livePals := map[int]bool{}
		for _, key := range prof.Pals.Keys() {
			if key.Part != pid {
				continue
			}
			st, _ := prof.Pals.Get(key)
			var tileVals []float64
			for _, m := range st.Tiles.Keys() {
				v, _ := st.Tiles.Get(m)
				tileVals = append(tileVals, v)
			}
			if awbase.PySum(tileVals) > 0 {
				livePals[key.Pal] = true
			}
		}
		missingPals := map[int]bool{}
		for p := range used {
			if !livePals[p] {
				missingPals[p] = true
			}
		}
		var resList []int
		for r := range sc.Resources {
			resList = append(resList, r)
		}
		sort.Ints(resList)
		missingBMs := map[int]bool{}
		for _, r := range resList {
			if r < len(data.Entries) && data.Entries[r].Type == awbase.RTBitmap &&
				!hasBitmap(prof, pid, r) {
				missingBMs[r] = true
			}
		}
		if len(missingPals) == 0 && len(missingBMs) == 0 {
			continue
		}

		vm := New(data, parts, ivars, prof, nil, strings)
		if err := vm.LoadPart(pid); err != nil {
			return err
		}

		// Locate every reachable op_setpal(p)
		type setpal struct{ pc, p int }
		var setpals []setpal
		seenAll := map[int]bool{}
		todoAll := []int{0}
		for len(todoAll) > 0 {
			pc := todoAll[len(todoAll)-1]
			todoAll = todoAll[:len(todoAll)-1]
			for 0 <= pc && pc < len(bc) && !seenAll[pc] {
				seenAll[pc] = true
				n, ok := awbase.InstrLen(bc, pc)
				if !ok || pc+n > len(bc) {
					break
				}
				op := bc[pc]
				w := func(o int) int { return awbase.Be16(bc[pc+o : pc+o+2]) }
				if op == 0x0B {
					setpals = append(setpals, setpal{pc, int(bc[pc+1]) & 31})
				}
				if op == 0x04 || op == 0x07 {
					todoAll = append(todoAll, w(1))
				} else if op == 0x08 || op == 0x09 {
					todoAll = append(todoAll, w(2))
				} else if op == 0x0A {
					todoAll = append(todoAll, w(n-2))
				}
				if op == 0x05 || op == 0x07 || op == 0x11 {
					break
				}
				pc += n
			}
		}

		palLinks := map[int]map[int]bool{}
		addLink := func(p2, p int) {
			if palLinks[p2] == nil {
				palLinks[p2] = map[int]bool{}
			}
			palLinks[p2][p] = true
		}
		staticPals := map[int]bool{}

		// runSetup traces straight-line room setup from startPC with real
		// inline call/ret handling, stopping at yield/kill/another op_setpal.
		runSetup := func(startPC, p int, needPal bool) ([]byte, int) {
			page := make([]byte, w*h)
			drawn := 0
			cstack := []int{}
			visPC := map[[2]int]bool{}
			pc := startPC
			steps := 0
			for 0 <= pc && pc < len(bc) && steps < 250 {
				if visPC[[2]int{pc, len(cstack)}] {
					break
				}
				visPC[[2]int{pc, len(cstack)}] = true
				steps++
				n, ok := awbase.InstrLen(bc, pc)
				if !ok || pc+n > len(bc) {
					break
				}
				op := bc[pc]
				w := func(o int) int { return awbase.Be16(bc[pc+o : pc+o+2]) }
				if op == 0x0B {
					p2 := int(bc[pc+1]) & 31
					if p2 != p {
						addLink(p2, p)
					}
					break
				} else if op == 0x04 { // CALL subroutine inline!
					if len(cstack) < 8 {
						cstack = append(cstack, pc+n)
						pc = w(1)
						continue
					}
				} else if op == 0x05 { // RET
					if len(cstack) == 0 {
						break
					}
					pc = cstack[len(cstack)-1]
					cstack = cstack[:len(cstack)-1]
					continue
				} else if op == 0x06 { // YIELD: check if next op is a fade op_setpal
					nxt := pc + n
					if nxt < len(bc) && bc[nxt] == 0x0B {
						p2 := int(bc[nxt+1]) & 31
						if p2 != p {
							addLink(p2, p)
						}
					}
					break
				} else if op == 0x07 { // JMP
					pc = w(1)
					continue
				} else if op == 0x11 { // KILL
					break
				} else if op == 0x0E && needPal { // FILL
					c := int(bc[pc+2]) & 15
					fillByte(page, byte(c))
					drawn++
				} else if op == 0x19 { // RESOURCE (bitmap)
					r := w(1)
					if r < len(data.Entries) && data.Entries[r].Type == awbase.RTBitmap {
						bd, err := data.Load(r)
						if err != nil {
							bd = nil
						}
						if len(bd) > 0 {
							if !hasBitmap(prof, pid, r) {
								prof.Bitmaps.Set(BMKey{pid, r}, p)
								totalBM++
							}
							if needPal {
								page = DecodeBitmap(bd)
								drawn += 10
							}
						}
					}
				} else if op == 0x12 && needPal { // STRING
					sid := w(1)
					x, y, c := int(bc[pc+3]), int(bc[pc+4]), int(bc[pc+5])
					copy(vm.Pages[0], page)
					vm.Psub[0] = false
					vm.Work = 0
					vm.drawText(sid, x, y, c)
					copy(page, vm.Pages[0])
					drawn++
				} else if (op&0x80) != 0 && needPal { // CINE polygon
					off := (((int(op) & 0x7F) << 8) | int(bc[pc+1])) * 2
					x, y := int(bc[pc+2]), int(bc[pc+3])
					if y > 199 {
						x += y - 199
						y = 199
					}
					copy(vm.Pages[0], page)
					vm.Work = 0
					vm.drawShape(vm.seg(0), off, x, y, 64, -1, 0)
					copy(page, vm.Pages[0])
					drawn++
				} else if (op&0x40) != 0 && needPal { // SPRITE polygon (literal coords)
					off := w(1) * 2
					i := pc + 3
					lit := true
					var x, y, zoom, segID int
					zoom, segID = 64, 0
					if op&0x20 == 0 {
						if op&0x10 == 0 {
							if i+2 > len(bc) {
								break
							}
							x = be16s(bc, i)
							i += 2
						} else {
							lit = false
							i++
						}
					} else {
						if i >= len(bc) {
							break
						}
						x = int(bc[i])
						if op&0x10 != 0 {
							x += 256
						}
						i++
					}
					if op&0x08 == 0 {
						if op&0x04 == 0 {
							if i+2 > len(bc) {
								break
							}
							y = be16s(bc, i)
							i += 2
						} else {
							lit = false
							i++
						}
					} else {
						if i >= len(bc) {
							break
						}
						y = int(bc[i])
						i++
					}
					if op&0x02 != 0 {
						if op&0x01 != 0 {
							segID = 1
						} else {
							if i >= len(bc) {
								break
							}
							zoom = int(bc[i])
						}
					} else if op&0x01 != 0 {
						lit = false
					}
					if lit && len(vm.seg(segID)) > 0 {
						copy(vm.Pages[0], page)
						vm.Work = 0
						vm.drawShape(vm.seg(segID), off, x, y, zoom, -1, 0)
						copy(page, vm.Pages[0])
						drawn++
					}
				}
				pc += n
			}
			return page, drawn
		}

		// First pass: also scan all reachable bitmaps across the CFG to map
		// any bitmap loaded inside a thread spawned right after op_setpal(p)
		if len(missingBMs) > 0 {
			type bEnt struct {
				pc, cp int
			}
			seenB := map[[2]int]bool{}
			todoB := []bEnt{{0, -1}}
			for len(todoB) > 0 {
				ent := todoB[len(todoB)-1]
				todoB = todoB[:len(todoB)-1]
				pc, cp := ent.pc, ent.cp
				for 0 <= pc && pc < len(bc) && !seenB[[2]int{pc, cp}] {
					seenB[[2]int{pc, cp}] = true
					n, ok := awbase.InstrLen(bc, pc)
					if !ok || pc+n > len(bc) {
						break
					}
					op := bc[pc]
					w := func(o int) int { return awbase.Be16(bc[pc+o : pc+o+2]) }
					if op == 0x0B {
						cp = int(bc[pc+1]) & 31
					} else if op == 0x19 && cp != -1 {
						r := w(1)
						if missingBMs[r] && !hasBitmap(prof, pid, r) {
							bd, err := data.Load(r)
							if err != nil {
								bd = nil
							}
							if len(bd) > 0 {
								prof.Bitmaps.Set(BMKey{pid, r}, cp)
								totalBM++
								if missingPals[cp] {
									recordStaticPage(prof, pid, cp, DecodeBitmap(bd), 0.25)
									staticPals[cp] = true
								}
							}
						}
					}
					if op == 0x04 {
						todoB = append(todoB, bEnt{w(1), cp})
					} else if op == 0x07 {
						todoB = append(todoB, bEnt{w(1), cp})
						break
					} else if op == 0x08 || op == 0x09 {
						todoB = append(todoB, bEnt{w(2), cp})
					} else if op == 0x0A {
						todoB = append(todoB, bEnt{w(n - 2), cp})
					} else if op == 0x05 || op == 0x11 {
						break
					}
					pc += n
				}
			}
		}

		for _, sp := range setpals {
			needPal := missingPals[sp.p]
			page, drawn := runSetup(sp.pc+3, sp.p, needPal)
			if needPal && drawn > 0 && distinctBytes(page) >= 2 {
				recordStaticPage(prof, pid, sp.p, page, 0.25)
				staticPals[sp.p] = true
			}
		}

		// Propagate fade/flash chains to palettes with no draws of their own.
		known := map[int]bool{}
		for p := range livePals {
			known[p] = true
		}
		for p := range staticPals {
			known[p] = true
		}
		changed := true
		for changed {
			changed = false
			var targets []int
			for p := range used {
				if !known[p] {
					targets = append(targets, p)
				}
			}
			sort.Ints(targets)
			for _, p := range targets {
				var preds []int
				for q := range palLinks[p] {
					if known[q] {
						preds = append(preds, q)
					}
				}
				sort.Ints(preds)
				if len(preds) == 0 {
					continue
				}
				src := preds[0]
				sst, _ := prof.Pals.Get(PartPal{pid, src})
				for _, q := range preds[1:] {
					sq, _ := prof.Pals.Get(PartPal{pid, q})
					if sq.Seconds > sst.Seconds {
						src, sst = q, sq
					}
				}
				dst := prof.Stats(pid, p)
				scale := 0.1 / max(sst.Seconds, 1e-6)
				dst.Seconds += 0.1
				dst.Frames++
				for c := 0; c < 16; c++ {
					dst.Pix[c] += sst.Pix[c] * scale
				}
				for _, m := range sst.Tiles.Keys() {
					wv, _ := sst.Tiles.Get(m)
					old, _ := dst.Tiles.Get(m)
					dst.Tiles.Set(m, old+wv*scale)
				}
				sk := StaleKey{pid, src, p}
				acc, found := prof.Stale.Get(sk)
				if !found {
					acc = make([]float64, 16)
					prof.Stale.Set(sk, acc)
				}
				for c := 0; c < 16; c++ {
					acc[c] += sst.Pix[c] * scale
				}
				known[p] = true
				staticPals[p] = true
				changed = true
			}
		}

		// Safety baseline: for every statically-profiled palette, ensure ALL
		// non-black colours in pals[p] keep a small presence so foreground
		// sprites (hero, enemies, lasers, text) drawn by other threads are
		// never dropped from the NES sub-palettes.
		var spList []int
		for p := range staticPals {
			spList = append(spList, p)
		}
		sort.Ints(spList)
		for _, p := range spList {
			st, _ := prof.Pals.Get(PartPal{pid, p})
			baseW := max(st.Seconds*0.05, 1e-2)
			for c := 0; c < 16; c++ {
				if awbase.Lum(pals[p][c]) >= 20 && st.Pix[c] == 0 {
					old, _ := st.Tiles.Get(1 << c)
					st.Tiles.Set(1<<c, old+baseW)
					st.Pix[c] += baseW * 4.0
				}
			}
		}

		totalPal += len(staticPals)
	}
	if (totalPal != 0 || totalBM != 0) && log != nil {
		log("  colour profile, static rooms/fades: +%d palettes, +%d bitmaps", totalPal, totalBM)
	}
	return nil
}

func hasBitmap(prof *Profile, pid, r int) bool {
	_, ok := prof.Bitmaps.Get(BMKey{pid, r})
	return ok
}
