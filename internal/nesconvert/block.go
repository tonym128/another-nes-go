package nesconvert

import (
	"sort"

	"github.com/tonym128/another-nes-go/internal/awbase"
	"github.com/tonym128/another-nes-go/internal/awvm"
	"github.com/tonym128/another-nes-go/internal/colourplan"
)

// bytesOf converts 0-255 ints to bytes (Python's bytes(list)).
func bytesOf(xs []int) []byte {
	b := make([]byte, len(xs))
	for i, v := range xs {
		b[i] = byte(v)
	}
	return b
}

// subColours: text colours whose own NES colour subtitles get.
const subColours = 4

// ColourBlock builds the part's colour block for the runtime: +0 the colour
// plan of each VM palette (32 bytes), +32 the NES colours of each palette
// (32 x 16), +544 the part's 4 most used text colours, +548 their own NES
// colour in each palette (32 x 4), +676 the plans, 48 bytes each. Plan 0 is
// the part-wide one from PartColours; the others come from colourplan, one
// per palette seen. tools/awnes.py colour_block.
func ColourBlock(pid int, pals [32][16]awbase.RGB, lut, lut2 [16]int, nes [32][16]int,
	mean [16]awbase.RGB, prof *awvm.Profile, textColour map[int]int, textOrder []int,
	log func(string, ...any), used map[int]bool) ([]byte, [32]int, map[int]*colourplan.Plan) {
	pack := func(nxt func(c, k int) int) []byte {
		out := make([]byte, 16)
		for c := 0; c < 16; c++ {
			v := 0
			for k := 0; k < 4; k++ {
				v += nxt(c, k) << (2 * k)
			}
			out[c] = byte(v)
		}
		return out
	}
	plan0 := append([]byte{}, bytesOf(lut[:])...)
	plan0 = append(plan0, bytesOf(lut2[:])...)
	plan0 = append(plan0, pack(func(c, k int) int { return lut[c] >> 6 })...)
	planBytes := [][]byte{plan0}
	index := map[string]int{string(plan0): 0}
	planOf := [32]int{}
	nesOut := nes
	plans := map[int]*colourplan.Plan{}
	if prof != nil {
		var zero []int
		for c := 0; c < 16; c++ {
			if awbase.Lum(mean[c]) < 20 {
				zero = append(zero, c)
			}
		}
		plans = colourplan.PlanPart(pid, pals, prof, zero, nil, used)
		// Part 16001 (intro) plan-level fixes (must run BEFORE packing 48-byte plans):
		// - Pal 14 (Lester's back & hair): route orphaned hair colours c=C (ginger)
		//   and c=E (dark auburn) into sub-palette 1 (dark brown $07 / auburn $17),
		//   while giving skin c=B light peach $36.
		// - Pal 15 (hand & keypad): route orphaned bright key c=F (221,221,153) to
		//   sub-palette 0 ($37 cream) instead of black.
		if pid == 16001 {
			if pl, ok := plans[14]; ok {
				pl.Home[0xC], pl.Idx[0xC] = 1, 1
				pl.Home[0xE], pl.Idx[0xE] = 1, 1
				for k := 0; k < 4; k++ {
					pl.Nxt[k][0xC] = 1
					pl.Nxt[k][0xE] = 1
				}
			}
			if pl, ok := plans[15]; ok {
				pl.Home[0xF], pl.Idx[0xF] = 0, 2
				for k := 0; k < 4; k++ {
					pl.Nxt[k][0xF] = 0
				}
			}
		}
		pids := make([]int, 0, len(plans))
		for p := range plans {
			pids = append(pids, p)
		}
		sort.Ints(pids)
		for _, p := range pids {
			pl := plans[p]
			b := make([]byte, 0, 48)
			for c := 0; c < 16; c++ {
				b = append(b, byte((pl.Home[c]<<6)|pl.Idx[c]))
			}
			b = append(b, bytesOf(pl.Idx[:])...)
			b = append(b, pack(func(c, k int) int { return pl.Nxt[k][c] })...)
			key := string(b)
			if _, ok := index[key]; !ok {
				index[key] = len(planBytes)
				planBytes = append(planBytes, b)
			}
			planOf[p] = index[key]
			nesOut[p] = colourplan.NesColours(pl, pals[p])
		}
		if pid == 16001 {
			if _, ok := plans[14]; ok {
				nesOut[14][5] = 0x07  // sub1 idx1 (c=6,C,E): dark brown hair
				nesOut[14][7] = 0x17  // sub1 idx3 (c=D): auburn hair midtone
				nesOut[14][15] = 0x36 // sub3 idx3 (c=B): natural light peach skin
			}
			if _, ok := plans[15]; ok {
				nesOut[15][6] = 0x35  // sub1 idx2 (c=8): dusty mauve (matches Amiga 170,119,153)
				nesOut[15][14] = 0x35 // sub3 idx2 (c=8): dusty mauve shaded palm/bezel
				nesOut[15][15] = 0x36 // sub3 idx3 (c=B): light peach fingers
			}
		}
		if log != nil {
			log("    colour plans: %d palettes seen, %d plans", len(plans), len(planBytes)-1)
		}
	}
	// the part's most used text colours (first-seen order breaks ties), and
	// their own NES colour in each palette
	keys := append([]int(nil), textOrder...)
	sort.SliceStable(keys, func(i, j int) bool {
		return textColour[keys[i]] > textColour[keys[j]]
	})
	if len(keys) > subColours {
		keys = keys[:subColours]
	}
	for len(keys) < subColours {
		if len(keys) > 0 {
			keys = append(keys, keys[0])
		} else {
			keys = append(keys, 0)
		}
	}
	own := make([]byte, 0, 4+32*subColours)
	for _, c := range keys {
		own = append(own, byte(c))
	}
	for p := 0; p < 32; p++ {
		for _, c := range keys {
			own = append(own, byte(colourplan.NesChoices(pals[p][c], 0.7)[0].I))
		}
	}
	block := make([]byte, 0, 32+512+len(own))
	for p := 0; p < 32; p++ {
		block = append(block, byte(planOf[p]))
	}
	for p := 0; p < 32; p++ {
		block = append(block, bytesOf(nesOut[p][:])...)
	}
	block = append(block, own...)
	for _, pb := range planBytes {
		block = append(block, pb...)
	}
	return block, planOf, plans
}
