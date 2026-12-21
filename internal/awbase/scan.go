package awbase

// InstrLen returns the length in bytes of the VM instruction at pc, or
// false when the opcode is not decodable. Port of tools/awnes.py instr_len.
func InstrLen(code []byte, pc int) (int, bool) {
	if pc >= len(code) {
		return 0, false
	}
	op := code[pc]
	if op&0x80 != 0 {
		return 4, true
	}
	if op&0x40 != 0 {
		n := 3
		if op&0x20 == 0 && op&0x10 == 0 {
			n += 2
		} else {
			n += 1
		}
		if op&0x08 == 0 && op&0x04 == 0 {
			n += 2
		} else {
			n += 1
		}
		if op&0x02 != 0 {
			if op&0x01 == 0 {
				n += 1
			}
		} else {
			if op&0x01 != 0 {
				n += 1
			}
		}
		return n, true
	}
	var fixed = map[int]int{
		0x00: 4, 0x01: 3, 0x02: 3, 0x03: 4, 0x04: 3, 0x05: 1, 0x06: 1, 0x07: 3,
		0x08: 4, 0x09: 4, 0x0B: 3, 0x0C: 4, 0x0D: 2, 0x0E: 3, 0x0F: 3, 0x10: 2,
		0x11: 1, 0x12: 6, 0x13: 3, 0x14: 4, 0x15: 4, 0x16: 4, 0x17: 4, 0x18: 6,
		0x19: 3, 0x1A: 6,
	}
	if op == 0x0A {
		if pc+1 >= len(code) {
			return 0, false
		}
		c := code[pc+1]
		x := 1
		if c&0x80 != 0 {
			x = 1
		} else if c&0x40 != 0 {
			x = 2
		} else {
			x = 1
		}
		return 3 + x + 2, true
	}
	n, ok := fixed[int(op)]
	if !ok {
		return 0, false
	}
	return n, true
}

// ScanOut is what scan_bytecode finds in a part's bytecode: the facts the
// converter needs (resources, palettes, string ids, counts of fills and
// text colours in the order they were first seen).
type ScanOut struct {
	Resources  map[int]bool
	Palettes   map[int]bool
	Sounds     int
	SoundRes   map[int]bool
	Music      int
	Modules    map[int]bool
	Strings    map[int]bool
	Bad        []int
	Parts      map[int]bool
	Fills      map[int]int // fill colour -> count, in first-seen order
	FillOrder  []int
	TextColour map[int]int // text colour -> count, in first-seen order
	TextOrder  []int
	Reached    int
}

func (s *ScanOut) bumpFill(c int) {
	if _, ok := s.Fills[c]; !ok {
		s.FillOrder = append(s.FillOrder, c)
	}
	s.Fills[c]++
}

func (s *ScanOut) bumpTextColour(c int) {
	if _, ok := s.TextColour[c]; !ok {
		s.TextOrder = append(s.TextOrder, c)
	}
	s.TextColour[c]++
}

// ScanBytecode follows every path from 0 and every thread entry of a part's
// bytecode (tools/awnes.py scan_bytecode).
func ScanBytecode(code []byte) *ScanOut {
	out := &ScanOut{
		Resources: map[int]bool{}, Palettes: map[int]bool{}, SoundRes: map[int]bool{},
		Modules: map[int]bool{}, Strings: map[int]bool{}, Parts: map[int]bool{},
		Fills: map[int]int{}, TextColour: map[int]int{},
	}
	seen := map[int]bool{}
	todo := []int{0}
	for len(todo) > 0 {
		pc := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for 0 <= pc && pc < len(code) && !seen[pc] {
			seen[pc] = true
			n, ok := InstrLen(code, pc)
			if !ok || pc+n > len(code) {
				out.Bad = append(out.Bad, pc)
				break
			}
			op := code[pc]
			w := func(o int) int { return Be16(code[pc+o : pc+o+2]) }
			switch {
			case op == 0x04 || op == 0x07:
				todo = append(todo, w(1))
			case op == 0x08 || op == 0x09:
				todo = append(todo, w(2))
			case op == 0x0A:
				todo = append(todo, w(n-2))
			case op == 0x0B:
				out.Palettes[int(code[pc+1])] = true
			case op == 0x0E:
				out.bumpFill(int(code[pc+2]) & 15)
			case op == 0x12:
				out.Strings[w(1)] = true
				out.bumpTextColour(int(code[pc+5]) & 15)
			case op == 0x18:
				out.Sounds++
				if w(1) != 0 {
					out.SoundRes[w(1)] = true
				}
			case op == 0x1A:
				out.Music++
				if w(1) != 0 {
					out.Modules[w(1)] = true
				}
			case op == 0x19:
				r := w(1)
				if r > 16000 {
					out.Parts[r] = true
				} else {
					out.Resources[r] = true
				}
			}
			if op == 0x05 || op == 0x07 || op == 0x11 {
				break
			}
			pc += n
		}
	}
	out.Reached = len(seen)
	return out
}

// ReadPalettes expands a palette resource into the 32 VM palettes of 16
// 4-bit colours each, as 0-255 RGB (tools/awnes.py read_palettes).
func ReadPalettes(data []byte) [32][16]RGB {
	var pals [32][16]RGB
	for p := 0; p < 32; p++ {
		for i := 0; i < 16; i++ {
			o := p*32 + i*2
			c := 0
			if o+2 <= len(data) {
				c = Be16(data[o : o+2])
			}
			pals[p][i] = RGB{
				float64((c>>8)&15) * 17,
				float64((c>>4)&15) * 17,
				float64(c&15) * 17,
			}
		}
	}
	return pals
}
