// Package fetch downloads the 1991 DOS shareware demo or extracts the Amiga
// full-game data from a local Steam Another World: 20th Anniversary Edition
// installation, and builds/merges config/strings.json from the executables.
package fetch

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

// UnLZEXE91 decompresses an LZEXE 0.91 packed DOS MZ executable, returning the
// unpacked load image and its original CS value.
func UnLZEXE91(exe []byte) ([]byte, int, error) {
	if len(exe) < 28 || exe[0] != 'M' || exe[1] != 'Z' {
		return nil, 0, fmt.Errorf("not a DOS MZ executable")
	}
	hdrSz := int(binary.LittleEndian.Uint16(exe[8:10])) * 16
	fab := bytes.Index(exe, []byte("*FAB*"))
	if fab < 0xF7 {
		return nil, 0, fmt.Errorf("LZEXE 0.91 marker (*FAB*) not found")
	}
	infoOff := fab - 0xF7
	if infoOff+14 > len(exe) {
		return nil, 0, fmt.Errorf("truncated LZEXE 0.91 header")
	}
	cs := int(binary.LittleEndian.Uint16(exe[infoOff+2 : infoOff+4]))
	compPara := int(binary.LittleEndian.Uint16(exe[infoOff+8 : infoOff+10]))
	srcEnd := hdrSz + compPara*16
	if hdrSz < 0 || srcEnd > len(exe) || hdrSz+2 > srcEnd {
		return nil, 0, fmt.Errorf("truncated LZEXE 0.91 stream")
	}
	src := exe[hdrSz:srcEnd]

	var out []byte
	pos := 0
	bits := binary.LittleEndian.Uint16(src[pos : pos+2])
	pos += 2
	cnt := 16

	getBit := func() (int, error) {
		b := int(bits & 1)
		bits >>= 1
		cnt--
		if cnt == 0 {
			if pos+2 > len(src) {
				return 0, fmt.Errorf("LZEXE 0.91 bit stream truncated")
			}
			bits = binary.LittleEndian.Uint16(src[pos : pos+2])
			pos += 2
			cnt = 16
		}
		return b, nil
	}

	for {
		b0, err := getBit()
		if err != nil {
			return nil, 0, err
		}
		if b0 != 0 {
			if pos >= len(src) {
				return nil, 0, fmt.Errorf("LZEXE 0.91 literal truncated")
			}
			out = append(out, src[pos])
			pos++
			continue
		}
		b1, err := getBit()
		if err != nil {
			return nil, 0, err
		}
		var length, span int
		if b1 == 0 {
			bl0, err := getBit()
			if err != nil {
				return nil, 0, err
			}
			bl1, err := getBit()
			if err != nil {
				return nil, 0, err
			}
			length = ((bl0 << 1) | bl1) + 2
			if pos >= len(src) {
				return nil, 0, fmt.Errorf("LZEXE 0.91 short match truncated")
			}
			span = int(src[pos]) | 0xFF00
			pos++
		} else {
			if pos+2 > len(src) {
				return nil, 0, fmt.Errorf("LZEXE 0.91 long match truncated")
			}
			lo, hi := int(src[pos]), int(src[pos+1])
			pos += 2
			span = (((hi >> 3) | 0xE0) << 8) | lo
			length = hi & 7
			if length == 0 {
				if pos >= len(src) {
					return nil, 0, fmt.Errorf("LZEXE 0.91 extended length truncated")
				}
				ext := int(src[pos])
				pos++
				if ext == 0 {
					break
				}
				if ext == 1 {
					continue
				}
				length = ext + 1
			} else {
				length += 2
			}
		}
		dist := 0x10000 - span
		if dist <= 0 || dist > len(out) {
			return nil, 0, fmt.Errorf("LZEXE 0.91 back-reference out of range")
		}
		for i := 0; i < length; i++ {
			out = append(out, out[len(out)-dist])
		}
	}
	return out, cs, nil
}

// UnEXEPACK decompresses a Microsoft EXEPACK DOS image whose header starts at cs*16.
func UnEXEPACK(img []byte, cs int) ([]byte, error) {
	hdrOff := cs * 16
	if hdrOff < 0 || hdrOff+18 > len(img) {
		return nil, fmt.Errorf("EXEPACK header out of range")
	}
	hasRB := (img[hdrOff+14] == 'R' && img[hdrOff+15] == 'B') ||
		(img[hdrOff+16] == 'R' && img[hdrOff+17] == 'B')
	if !hasRB {
		return nil, fmt.Errorf("EXEPACK signature (RB) not found")
	}
	destLen := int(binary.LittleEndian.Uint16(img[hdrOff+12 : hdrOff+14]))

	srcEnd := hdrOff
	for srcEnd > 0 && img[srcEnd-1] == 0xFF {
		srcEnd--
	}
	dst := make([]byte, destLen*16)
	si := srcEnd
	di := len(dst)

	for {
		if si < 3 {
			return nil, fmt.Errorf("EXEPACK stream truncated")
		}
		si--
		cmd := img[si]
		si -= 2
		cnt := int(binary.LittleEndian.Uint16(img[si : si+2]))
		switch cmd & 0xFE {
		case 0xB0:
			if si < 1 {
				return nil, fmt.Errorf("EXEPACK fill truncated")
			}
			si--
			fill := img[si]
			di -= cnt
			if di < 0 {
				return nil, fmt.Errorf("EXEPACK output underflow")
			}
			for i := 0; i < cnt; i++ {
				dst[di+i] = fill
			}
		case 0xB2:
			si -= cnt
			di -= cnt
			if si < 0 || di < 0 {
				return nil, fmt.Errorf("EXEPACK copy out of bounds")
			}
			copy(dst[di:di+cnt], img[si:si+cnt])
		default:
			return nil, fmt.Errorf("unknown EXEPACK command 0x%02X", cmd)
		}
		if cmd&1 != 0 {
			break
		}
	}
	if si > 0 {
		if si > len(dst) {
			return nil, fmt.Errorf("EXEPACK prefix exceeds output")
		}
		copy(dst[:si], img[:si])
	}
	return dst, nil
}

func latin1ToString(b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		if c == '\r' {
			sb.WriteByte('\n')
		} else {
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}

// ParseStringTable parses Another World's embedded string table
// (dc.w id / dc.b str, 0, 0 / even). bigEndian is true for Amiga, false for DOS.
func ParseStringTable(buf []byte, bigEndian bool) (map[int]string, error) {
	var anchor []byte
	if bigEndian {
		anchor = append([]byte{0x00, 0x01}, []byte("P E A N U T")...)
	} else {
		anchor = append([]byte{0x01, 0x00}, []byte("P E A N U T")...)
	}
	start := bytes.Index(buf, anchor)
	if start < 0 {
		return nil, fmt.Errorf("string table not found in executable")
	}
	pos := start
	out := make(map[int]string)
	for pos+2 <= len(buf) {
		var sid int
		if bigEndian {
			sid = int(binary.BigEndian.Uint16(buf[pos : pos+2]))
		} else {
			sid = int(binary.LittleEndian.Uint16(buf[pos : pos+2]))
		}
		if sid == 0xFFFF || sid == 0 {
			break
		}
		pos += 2
		end := bytes.IndexByte(buf[pos:], 0)
		if end < 0 {
			break
		}
		out[sid] = latin1ToString(buf[pos : pos+end])
		pos += end + 2
		if (pos-start)&1 != 0 {
			pos++
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("string table was empty")
	}
	return out, nil
}

// ExtractDOSDemoStrings extracts the string table from OOTWDEMO.EXE
// (handling LZEXE 0.91 and/or Microsoft EXEPACK compression).
func ExtractDOSDemoStrings(exe []byte) (map[int]string, error) {
	buf := exe
	hasCS := false
	cs := 0
	if bytes.Contains(buf, []byte("*FAB*")) {
		var err error
		buf, cs, err = UnLZEXE91(buf)
		if err != nil {
			return nil, err
		}
		hasCS = true
	} else if len(buf) >= 28 && buf[0] == 'M' && buf[1] == 'Z' {
		hdrSz := int(binary.LittleEndian.Uint16(buf[8:10])) * 16
		cs = int(binary.LittleEndian.Uint16(buf[22:24]))
		if hdrSz <= len(buf) {
			buf = buf[hdrSz:]
			hasCS = true
		}
	}
	if hasCS {
		hdrOff := cs * 16
		if hdrOff >= 0 && hdrOff+18 <= len(buf) &&
			((buf[hdrOff+14] == 'R' && buf[hdrOff+15] == 'B') ||
				(buf[hdrOff+16] == 'R' && buf[hdrOff+17] == 'B')) {
			var err error
			buf, err = UnEXEPACK(buf, cs)
			if err != nil {
				return nil, err
			}
		}
	}
	return ParseStringTable(buf, false)
}

// ExtractAmigaStrings extracts the string table from the Amiga `another` executable.
func ExtractAmigaStrings(exe []byte) (map[int]string, error) {
	return ParseStringTable(exe, true)
}

// FormatStringsJSON renders strings in the exact deterministic format Python's
// write_strings_json writes (keys sorted by numeric ID, 1-space indent, no HTML
// escaping, trailing newline).
func FormatStringsJSON(strs map[int]string) ([]byte, error) {
	keys := make([]int, 0, len(strs))
	for k := range strs {
		keys = append(keys, k)
	}
	sort.Ints(keys)

	var buf bytes.Buffer
	buf.WriteString("{\n")
	for i, k := range keys {
		fmt.Fprintf(&buf, " \"0x%03X\": ", k)
		var valBuf bytes.Buffer
		enc := json.NewEncoder(&valBuf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(strs[k]); err != nil {
			return nil, err
		}
		// enc.Encode appends a trailing '\n'
		b := bytes.TrimSuffix(valBuf.Bytes(), []byte("\n"))
		buf.Write(b)
		if i+1 < len(keys) {
			buf.WriteByte(',')
		}
		buf.WriteByte('\n')
	}
	buf.WriteString("}\n")
	return buf.Bytes(), nil
}

// WriteStringsJSON writes or merges strings into path, creating parent
// directories as needed. Returns (extractedCount, totalCount, err).
func WriteStringsJSON(path string, strs map[int]string, merge bool) (int, int, error) {
	merged := make(map[int]string, len(strs))
	if merge {
		if raw, err := os.ReadFile(path); err == nil {
			m, err := awbase.Object(raw)
			if err != nil {
				return 0, 0, fmt.Errorf("parse existing %s: %w", path, err)
			}
			for k, v := range m {
				id, err := awbase.ParseNum(k)
				if err != nil {
					return 0, 0, fmt.Errorf("parse key %q in %s: %w", k, path, err)
				}
				if s, ok := v.(string); ok {
					merged[id] = s
				}
			}
		} else if !os.IsNotExist(err) {
			return 0, 0, err
		}
	}
	for k, v := range strs {
		merged[k] = v
	}

	out, err := FormatStringsJSON(merged)
	if err != nil {
		return 0, 0, err
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return 0, 0, err
		}
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		return 0, 0, err
	}
	return len(strs), len(merged), nil
}
