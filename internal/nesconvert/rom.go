package nesconvert

import (
	"fmt"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

// Rom places converted blobs into 8 KB PRG banks, reusing a placement for a
// repeated key. tools/awnes.py Rom.
type Rom struct {
	Banks  map[int][]byte
	Next   int
	placed map[string]int
}

// NewRom starts placing at the first data bank.
func NewRom() *Rom {
	return &Rom{Banks: map[int][]byte{}, Next: awbase.FirstData, placed: map[string]int{}}
}

// Place stores data in consecutive banks (at least one, $FF-filled) under
// key, returning the first bank.
func (r *Rom) Place(key string, data []byte) int {
	if first, ok := r.placed[key]; ok {
		return first
	}
	first := r.Next
	n := max(len(data), 1)
	for i := 0; i < n; i += awbase.Bank {
		end := min(i+awbase.Bank, len(data))
		chunk := make([]byte, awbase.Bank)
		copy(chunk, data[i:end])
		for j := end - i; j < awbase.Bank; j++ {
			chunk[j] = 0xFF
		}
		r.Banks[r.Next] = chunk
		r.Next++
	}
	r.placed[key] = first
	return first
}

// NesHeader: the NES 2.0 header (bytes 0-7 iNES 1.0-compatible) for a ROM of
// prgBanks 8 KB banks. tools/awnes.py nes_header.
func NesHeader(prgBanks int) ([]byte, error) {
	prg16 := prgBanks / 2
	if prg16 > 0xFF {
		return nil, fmt.Errorf("needs exponent-multiplier notation for >255 PRG banks")
	}
	return []byte{0x4E, 0x45, 0x53, 0x1A, byte(prg16 & 0xFF), 0,
		0x50, 0x08, 0, 0, 0x0A, 0x07, 0, 0, 0, 0}, nil
}
