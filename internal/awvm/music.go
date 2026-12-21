package awvm

import "github.com/tonym128/another-nes-go/internal/awbase"

// Music keeps only the timing of a module's rows and its marks (the $F4
// music-mark variable), which keep the converted scripts in step. Port of
// tools/awvm.py Music.
type Music struct {
	Mod   []byte
	Delay int
	Nord  int
	Order int
	Row   int
	Acc   float64
}

// Start begins a module at order `pos` (Python's Music.start); short or
// broken modules are ignored.
func (m *Music) Start(mod []byte, delay, pos int) {
	if len(mod) < 0xC0 {
		m.Mod = nil
		return
	}
	m.Mod = mod
	if delay == 0 {
		delay = awbase.Be16(mod[0:2])
	}
	if delay == 0 {
		delay = 1
	}
	m.Delay = delay
	m.Nord = min(128, awbase.Be16(mod[0x3E:0x40]))
	m.Order, m.Row, m.Acc = pos, 0, 0.0
}

// Tempo sets the row delay of a running module (op $1A with a zero resource).
func (m *Music) Tempo(delay int) {
	if len(m.Mod) > 0 && delay != 0 {
		m.Delay = delay
	}
}

// Advance steps the module `frames` VM frames, raising the music mark when a
// row carries one.
func (m *Music) Advance(frames float64, vars *[256]int32) {
	if m.Mod == nil {
		return
	}
	m.Acc += frames
	perRow := float64(m.Delay) * 60 / 7050 * 60 / 1000
	for m.Mod != nil && m.Acc >= perRow {
		m.Acc -= perRow
		if m.Order >= m.Nord {
			m.Mod = nil
			return
		}
		pat := int(m.Mod[0x40+m.Order])
		base := 0xC0 + pat*1024 + m.Row*16
		for ch := 0; ch < 4; ch++ {
			o := base + ch*4
			if o+4 <= len(m.Mod) {
				n1 := awbase.Be16(m.Mod[o : o+2])
				n2 := awbase.Be16(m.Mod[o+2 : o+4])
				if n1 == 0xFFFD {
					vars[varMusicMark] = int32(awbase.S16(n2))
				}
			}
		}
		m.Row++
		if m.Row == 64 {
			m.Row = 0
			m.Order++
		}
	}
}
