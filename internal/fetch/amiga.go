package fetch

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tonym128/another-nes-go/internal/bytekiller"
)

// ExtractADF reads all files from an Amiga OFS/FFS 880 KB floppy image (.adf),
// returning lower-cased paths mapped to file contents.
func ExtractADF(path string) (map[string][]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 901120 || string(raw[:3]) != "DOS" {
		return nil, fmt.Errorf("%s is not an Amiga DOS floppy image", path)
	}
	isFFS := (raw[3] & 1) != 0
	numBlocks := len(raw) / 512

	blk := func(n uint32) ([]byte, error) {
		if int(n) >= numBlocks {
			return nil, fmt.Errorf("ADF block %d out of range", n)
		}
		off := int(n) * 512
		return raw[off : off+512], nil
	}

	readFile := func(hdrBlk uint32) ([]byte, error) {
		fb, err := blk(hdrBlk)
		if err != nil {
			return nil, err
		}
		sz := int(binary.BigEndian.Uint32(fb[324:328]))
		out := make([]byte, 0, sz)
		cur := hdrBlk
		for cur != 0 && len(out) < sz {
			b, err := blk(cur)
			if err != nil {
				return nil, err
			}
			cnt := int(binary.BigEndian.Uint32(b[8:12]))
			if cnt > 72 {
				cnt = 72
			}
			for i := 0; i < cnt; i++ {
				db := binary.BigEndian.Uint32(b[308-i*4 : 312-i*4])
				d, err := blk(db)
				if err != nil {
					return nil, err
				}
				if isFFS {
					out = append(out, d...)
				} else {
					dlen := int(binary.BigEndian.Uint32(d[12:16]))
					if 24+dlen > 512 {
						return nil, fmt.Errorf("ADF OFS data block %d length %d out of range", db, dlen)
					}
					out = append(out, d[24:24+dlen]...)
				}
			}
			cur = binary.BigEndian.Uint32(b[504:508])
		}
		if len(out) > sz {
			out = out[:sz]
		}
		return out, nil
	}

	files := make(map[string][]byte)
	var walk func(bnum uint32, prefix string) error
	walk = func(bnum uint32, prefix string) error {
		b, err := blk(bnum)
		if err != nil {
			return err
		}
		for i := 0; i < 72; i++ {
			cur := binary.BigEndian.Uint32(b[24+i*4 : 28+i*4])
			for cur != 0 {
				fb, err := blk(cur)
				if err != nil {
					return err
				}
				st := binary.BigEndian.Uint32(fb[508:512])
				nl := int(fb[432])
				if 433+nl > 512 {
					return fmt.Errorf("ADF name length %d out of range", nl)
				}
				name := latin1ToString(fb[433 : 433+nl])
				switch st {
				case 2:
					if err := walk(cur, prefix+name+"/"); err != nil {
						return err
					}
				case 0xFFFFFFFD:
					data, err := readFile(cur)
					if err != nil {
						return err
					}
					files[strings.ToLower(prefix+name)] = data
				}
				cur = binary.BigEndian.Uint32(fb[496:500])
			}
		}
		return nil
	}

	if err := walk(880, ""); err != nil {
		return nil, err
	}
	return files, nil
}

// FindMemlist locates the 20-byte-per-entry resource table embedded in the
// Amiga `another` executable (terminated by a 0xFF state byte).
func FindMemlist(exe []byte) ([]byte, error) {
	for off := 0; off < len(exe)-20*30; off += 2 {
		e20 := exe[off+20*20 : off+21*20]
		e23 := exe[off+23*20 : off+24*20]
		e26 := exe[off+26*20 : off+27*20]
		if e20[1] == 3 && e23[1] == 3 && e26[1] == 3 {
			if binary.BigEndian.Uint32(e20[16:20]) == 2048 &&
				binary.BigEndian.Uint32(e23[16:20]) == 2048 &&
				binary.BigEndian.Uint32(e26[16:20]) == 2048 {
				end := off
				for end+20 <= len(exe) && exe[end] != 0xFF {
					end += 20
				}
				if end+20 > len(exe) {
					return nil, fmt.Errorf("MEMLIST terminator not found")
				}
				out := make([]byte, end+20-off)
				copy(out, exe[off:end+20])
				return out, nil
			}
		}
	}
	return nil, fmt.Errorf("MEMLIST table not found in Amiga executable")
}

// FindADFs locates .adf floppy images inside src or src/Bonus/rom Amiga.
func FindADFs(src string) ([]string, error) {
	candidates := []string{src, filepath.Join(src, "Bonus", "rom Amiga")}
	for _, d := range candidates {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		var adfs []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".adf") {
				adfs = append(adfs, filepath.Join(d, e.Name()))
			}
		}
		if len(adfs) > 0 {
			sort.Strings(adfs)
			return adfs, nil
		}
	}
	return nil, fmt.Errorf("no .adf files found in %s (or Bonus/rom Amiga/)", src)
}

// ExtractAmiga extracts MEMLIST.BIN and BANKxx from Amiga ADFs in src into
// outDir, verifies ByteKiller decompression of every present resource, and
// (when stringsPath != "") writes/merges config/strings.json from `another`.
func ExtractAmiga(src, outDir, stringsPath string, log func(string, ...any)) error {
	adfs, err := FindADFs(src)
	if err != nil {
		return err
	}
	files := make(map[string][]byte)
	for _, p := range adfs {
		log("reading %s", filepath.Base(p))
		part, err := ExtractADF(p)
		if err != nil {
			return err
		}
		for k, v := range part {
			files[k] = v
		}
	}
	exe, ok := files["another"]
	if !ok {
		return fmt.Errorf(`Amiga executable "another" not found in ADFs`)
	}
	memlist, err := FindMemlist(exe)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "MEMLIST.BIN"), memlist, 0o644); err != nil {
		return err
	}

	var banks []string
	for k := range files {
		if strings.HasPrefix(k, "bank") {
			banks = append(banks, k)
		}
	}
	sort.Strings(banks)
	for _, b := range banks {
		if err := os.WriteFile(filepath.Join(outDir, strings.ToUpper(b)), files[b], 0o644); err != nil {
			return err
		}
	}

	// Verify decompression of every present resource
	okCount := 0
	missingBanks := make(map[string]bool)
	missingCount := 0
	for i := 0; i <= len(memlist)-20; i += 20 {
		e := memlist[i : i+20]
		if e[0] == 0xFF {
			break
		}
		bk := e[7]
		if bk == 0 {
			continue
		}
		bname := fmt.Sprintf("bank%02x", bk)
		bdata, exists := files[bname]
		if !exists {
			missingCount++
			missingBanks[strings.ToUpper(bname)] = true
			continue
		}
		o2 := int(binary.BigEndian.Uint32(e[8:12]))
		pk := int(binary.BigEndian.Uint32(e[12:16]))
		sz := int(binary.BigEndian.Uint32(e[16:20]))
		if o2+pk > len(bdata) {
			return fmt.Errorf("resource 0x%02X exceeds %s", i/20, strings.ToUpper(bname))
		}
		chunk := bdata[o2 : o2+pk]
		var data []byte
		if pk == sz {
			data = chunk
		} else {
			data, err = bytekiller.Decompress(chunk)
			if err != nil {
				return fmt.Errorf("resource 0x%02X: %w", i/20, err)
			}
		}
		if len(data) != sz {
			return fmt.Errorf("resource 0x%02X unpacked to %d bytes, expected %d", i/20, len(data), sz)
		}
		okCount++
	}
	log("extracted MEMLIST.BIN + %d banks to %s (%d resources verified)", len(banks), outDir, okCount)
	if missingCount > 0 {
		var names []string
		for k := range missingBanks {
			names = append(names, k)
		}
		sort.Strings(names)
		log("  note: %d copy-protection resource(s) omitted (absent bank(s): %s)",
			missingCount, strings.Join(names, ", "))
	}

	if stringsPath != "" {
		strs, err := ExtractAmigaStrings(exe)
		if err != nil {
			return fmt.Errorf("extract Amiga strings: %w", err)
		}
		nExt, nTot, err := WriteStringsJSON(stringsPath, strs, true)
		if err != nil {
			return err
		}
		log("wrote %s (%d full-game strings extracted, %d total)", stringsPath, nExt, nTot)
	}
	return nil
}
