// Package awvm runs the Another World VM (tools/awvm.py): the bytecode
// interpreter used to profile what each part shows on screen, so the colour
// planner knows which VM colours really share tiles and which pictures stay
// across a palette change.
package awvm

import (
	"github.com/tonym128/another-nes-go/internal/awbase"
	"github.com/tonym128/another-nes-go/internal/ordmap"
)

// Stats: what one VM palette showed — weighted colour counts and tile sets.
type Stats struct {
	Pix     [16]float64               // colour -> pixels x seconds
	Tiles   *ordmap.Map[int, float64] // tile colour bitmask -> tiles x seconds
	Seconds float64
	Frames  int
}

func newStats() *Stats {
	return &Stats{Tiles: ordmap.New[int, float64]()}
}

// PartPal keys the profile's per-palette stats.
type PartPal struct{ Part, Pal int }

// LinkKey keys palette-to-palette pixel sharing.
type LinkKey struct {
	Part, A, B int
}

// StaleKey keys a picture drawn under one palette and shown under another.
type StaleKey struct {
	Part, Under, Shown int
}

// BMKey keys the palette a bitmap resource loaded under.
type BMKey struct {
	Part, Res int
}

// Profile collects what a profiling run showed.
type Profile struct {
	Pals      *ordmap.Map[PartPal, *Stats]
	Links     *ordmap.Map[LinkKey, float64]
	Stale     *ordmap.Map[StaleKey, []float64]
	Bitmaps   *ordmap.Map[BMKey, int]
	PartsSeen []int
	Seconds   *ordmap.Map[int, float64]
	Draws     map[DrawKey]int
	Overlays  *Overlays // nil: no recorded play to find them with
}

// DrawKey keys how often a shape was drawn: its polygon resource and offset.
type DrawKey struct{ Res, Off int }

// NewProfile makes an empty profile.
func NewProfile() *Profile {
	return &Profile{
		Pals:    ordmap.New[PartPal, *Stats](),
		Links:   ordmap.New[LinkKey, float64](),
		Stale:   ordmap.New[StaleKey, []float64](),
		Bitmaps: ordmap.New[BMKey, int](),
		Seconds: ordmap.New[int, float64](),
		Draws:   map[DrawKey]int{},
	}
}

// Stats returns the stats for a palette, creating them if new (Python's
// Profile.stats: pals.setdefault((part, pal), Stats())).
func (p *Profile) Stats(part, pal int) *Stats {
	return p.Pals.SetDefault(PartPal{part, pal}, newStats())
}

// Area is the screen area the stale weights are normalised by.
func Area() int { return awbase.ScrW * awbase.ScrH }
