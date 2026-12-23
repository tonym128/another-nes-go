package nesconvert

import (
	"fmt"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

// NesTimer: Amiga period of a note -> NES pulse timer. The VM plays samples
// at 7159092 / (2 x period) Hz; with no way to know each sample's own pitch,
// period 428 is taken as middle C (261.6 Hz), the usual tracker tuning.
// tools/awnes.py nes_timer.
func NesTimer(period int) int {
	f := 261.63 * 428 / float64(period)
	t := int(awbase.PyRound(float64(cpuHz)/(16*f))) - 1
	for t > 0x7FF { // too low for a pulse: an octave up
		t /= 2
	}
	for t < 8 {
		t *= 2
	}
	return t
}

// ConvertMusic: a VM music module -> the NES player's block (one 8 KB bank
// at most): +0 orders, +1/+2 frames per row x 256, +3 order list (pattern
// slots), then 2-byte stream addresses per slot, then the row streams. A
// row: a flags byte (bits 0-3 channel has an event, bit 4 mark), the mark
// value (2 bytes) if any, then per channel: $00-$3F note (volume) + timer lo,
// timer hi; $40 stop; $80-$BF volume only. base: the block's address, $A000 plus
// whole pages. tools/awnes.py convert_music.
func ConvertMusic(mod []byte, base int) ([]byte, error) {
	if len(mod) < 0xC0 {
		return nil, nil
	}
	delay := awbase.Be16(mod[0:2])
	if delay == 0 {
		delay = 1
	}
	inst := [15][2]int{}
	for i := 0; i < 15; i++ {
		inst[i] = [2]int{
			awbase.Be16(mod[2+i*4 : 4+i*4]),
			awbase.Be16(mod[4+i*4 : 6+i*4]),
		}
	}
	nord := min(128, awbase.Be16(mod[0x3E:0x40]))
	orders := make([]int, nord)
	for i := range orders {
		orders[i] = int(mod[0x40+i])
	}
	step := int(awbase.PyRound(float64(delay) * 60 / 7050 * 60 / 1000 * 256))
	slots := make([]int, 0, nord)
	seen := map[int]bool{}
	for _, o := range orders {
		if !seen[o] {
			seen[o] = true
			slots = append(slots, o)
		}
	}
	// Python sorts the set of pattern slots
	sortInts(slots)
	var streams [][]byte
	for _, pat := range slots {
		var out []byte
		base := 0xC0 + pat*1024
		for row := 0; row < 64; row++ {
			flags := 0
			mark := -1
			var ev []byte
			for ch := 0; ch < 4; ch++ {
				o := base + row*16 + ch*4
				if o+4 > len(mod) {
					continue
				}
				n1 := awbase.Be16(mod[o : o+2])
				n2 := awbase.Be16(mod[o+2 : o+4])
				if n1 == 0xFFFD {
					mark = n2
					continue
				}
				sample := n2 >> 12
				vol := -1
				if sample != 0 && inst[sample-1][0] != 0 {
					vol = inst[sample-1][1]
					eff, prm := (n2>>8)&15, n2&0xFF
					if eff == 5 {
						vol = min(0x3F, vol+prm)
					} else if eff == 6 {
						vol = max(0, vol-prm)
					}
					vol = min(0x3F, vol)
				}
				if n1 == 0xFFFE {
					flags |= 1 << ch
					ev = append(ev, 0x40)
				} else if n1 != 0 && vol >= 0 {
					t := NesTimer(n1)
					flags |= 1 << ch
					ev = append(ev, byte(vol), byte(t&0xFF), byte(t>>8))
				} else if vol >= 0 {
					flags |= 1 << ch
					ev = append(ev, byte(0x80|vol))
				}
			}
			if mark >= 0 {
				flags |= 0x10
				out = append(out, byte(flags), byte(mark&0xFF), byte(mark>>8))
			} else {
				out = append(out, byte(flags))
			}
			out = append(out, ev...)
		}
		streams = append(streams, out)
	}
	head := []byte{byte(nord), byte(step & 0xFF), byte(min(0xFF, step>>8))}
	for _, o := range orders {
		for i, s := range slots {
			if s == o {
				head = append(head, byte(i))
				break
			}
		}
	}
	addr := base + len(head) + 2*len(slots)
	var table []byte
	for _, st := range streams {
		table = append(table, byte(addr), byte(addr>>8))
		addr += len(st)
	}
	block := append(append([]byte{}, head...), table...)
	for _, st := range streams {
		block = append(block, st...)
	}
	if len(block) > awbase.Bank {
		return nil, fmt.Errorf("a music module needs %d bytes; the player takes 8 KB", len(block))
	}
	return block, nil
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}
