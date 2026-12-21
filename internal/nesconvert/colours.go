// Package nesconvert converts Another World VM data files into an NES ROM:
// the Go port of tools/awnes.py's convert(), byte for byte.
package nesconvert

import (
	"math"
	"sort"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

func sq(v float64) float64 { return v * v }

// errF is the weighted squared distance part_colours and convert_bitmap use.
func errF(a, b awbase.RGB) float64 {
	return 3*sq(a[0]-b[0]) + 4*sq(a[1]-b[1]) + 2*sq(a[2]-b[2])
}

// nearestNes: the closest NES choice to an RGB colour (black collapses to
// $0F). tools/awnes.py nearest_nes.
func nearestNes(rgb awbase.RGB) int {
	best, bd := 0x0F, math.Inf(1)
	for _, i := range awbase.NESChoices {
		r, g, b := awbase.NESRGB[i][0], awbase.NESRGB[i][1], awbase.NESRGB[i][2]
		d := 3*sq(float64(r)-rgb[0]) + 4*sq(float64(g)-rgb[1]) + 2*sq(float64(b)-rgb[2])
		if d < bd {
			best, bd = i, d
		}
	}
	if awbase.NESRGB[best] == [3]int{0, 0, 0} {
		return 0x0F
	}
	return best
}

// PartColours places each VM colour in one of 4 background palettes (3
// colours each) or on the shared black backdrop, so drawing never depends on
// the palette in effect. common is a VM colour seen under everything (the
// page fill or the backdrop's main colour): it gets its brightness slot in
// all four palettes. Returns the LUT (palette << 6 | index, index 0 =
// backdrop), the dither LUT2, the 32 x 16 NES colours and the mean colour of
// each VM colour. tools/awnes.py part_colours.
func PartColours(pals [32][16]awbase.RGB, used map[int]bool, common *int) (
	lut, lut2 [16]int, nes [32][16]int, mean [16]awbase.RGB) {
	var live []int
	for p := 0; p < 32; p++ {
		if used[p] || len(used) == 0 {
			nonZero := false
			for i := 0; i < 16 && !nonZero; i++ {
				c := pals[p][i]
				if c[0] != 0 || c[1] != 0 || c[2] != 0 {
					nonZero = true
				}
			}
			if nonZero {
				live = append(live, p)
			}
		}
	}
	if len(live) == 0 {
		live = []int{0}
	}
	// feats[c]: every live palette's colour c, channels flattened
	feats := make([][]float64, 16)
	for c := 0; c < 16; c++ {
		for _, p := range live {
			for i := 0; i < 3; i++ {
				feats[c] = append(feats[c], float64(pals[p][c][i]))
			}
		}
	}
	for c := 0; c < 16; c++ {
		for i := 0; i < 3; i++ {
			s := 0.0
			for _, p := range live {
				s += pals[p][c][i]
			}
			mean[c][i] = s / float64(len(live))
		}
	}
	meanl := [16]float64{}
	for c := 0; c < 16; c++ {
		meanl[c] = awbase.Lum(mean[c])
	}
	var black, rest []int
	blackSet := map[int]bool{}
	for c := 0; c < 16; c++ {
		if meanl[c] < 20 {
			black = append(black, c)
			blackSet[c] = true
		} else {
			rest = append(rest, c)
		}
	}
	k := min(12, len(rest))
	var groups [][]int
	gmean := func(g []int) awbase.RGB {
		var m awbase.RGB
		for i := 0; i < 3; i++ {
			terms := make([]float64, len(g))
			for j, c := range g {
				terms[j] = mean[c][i]
			}
			m[i] = awbase.PySum(terms) / float64(len(g))
		}
		return m
	}
	if len(rest) > 0 {
		// k-means over the flattened colour features
		order := append([]int(nil), rest...)
		sort.SliceStable(order, func(i, j int) bool {
			return meanl[order[i]] < meanl[order[j]]
		})
		nOrd := len(order)
		denom := max(1, k-1)
		cents := make([][]float64, k)
		for i := 0; i < k; i++ {
			idx := int(awbase.PyRound(float64(i) * float64(nOrd-1) / float64(denom)))
			cents[i] = append([]float64(nil), feats[order[idx]]...)
		}
		assign := map[int]int{}
		for iter := 0; iter < 20; iter++ {
			for _, c := range rest {
				bestJ, bestD := 0, math.Inf(1)
				for j := 0; j < k; j++ {
					d := 0.0
					for t := range feats[c] {
						d += sq(feats[c][t] - cents[j][t])
					}
					if d < bestD {
						bestJ, bestD = j, d
					}
				}
				assign[c] = bestJ
			}
			for j := 0; j < k; j++ {
				var mem []int
				for _, c := range rest {
					if assign[c] == j {
						mem = append(mem, c)
					}
				}
				if len(mem) > 0 {
					for t := range feats[rest[0]] {
						s := 0.0
						for _, c := range mem {
							s += feats[c][t]
						}
						cents[j][t] = s / float64(len(mem))
					}
				}
			}
		}
		for j := 0; j < k; j++ {
			var g []int
			for _, c := range rest {
				if assign[c] == j {
					g = append(g, c)
				}
			}
			if len(g) > 0 {
				groups = append(groups, g)
			}
		}
	}
	// Index = brightness band in every palette, palette = hue column.
	sort.SliceStable(groups, func(i, j int) bool {
		return awbase.Lum(gmean(groups[i])) < awbase.Lum(gmean(groups[j]))
	})
	var shared []int
	if common != nil && !blackSet[*common] {
		sharedAt := -1
		for gi, g := range groups {
			found := false
			for _, c := range g {
				if c == *common {
					found = true
					break
				}
			}
			if found {
				shared, sharedAt = g, gi
				break
			}
		}
		if sharedAt >= 0 {
			groups = append(groups[:sharedAt], groups[sharedAt+1:]...)
		}
	}
	n := len(groups)
	slots := map[[2]int][]int{}
	sb := -1
	var bands [3][][]int
	if shared != nil {
		// its own band in every palette; the other colours share the other two
		gl := awbase.Lum(gmean(shared))
		sb = 0
		if gl >= 85 {
			sb = 1
			if gl >= 170 {
				sb = 2
			}
		}
		var others []int
		for b := 0; b < 3; b++ {
			if b != sb {
				others = append(others, b)
			}
		}
		bands[others[0]] = groups[:n/2]
		bands[others[1]] = groups[n/2:]
		for pi := 0; pi < 4; pi++ {
			slots[[2]int{pi, sb + 1}] = shared
		}
		for _, c := range shared {
			lut[c] = sb + 1
		}
	} else {
		for b := 0; b < 3; b++ {
			bands[b] = groups[n*b/3 : n*(b+1)/3]
		}
	}
	for bi := 0; bi < 3; bi++ {
		if bi == sb {
			continue
		}
		band := bands[bi]
		sort.SliceStable(band, func(i, j int) bool {
			hi, hj := awbase.Hue(gmean(band[i])), awbase.Hue(gmean(band[j]))
			if hi != hj {
				return hi < hj
			}
			return awbase.Lum(gmean(band[i])) < awbase.Lum(gmean(band[j]))
		})
		for len(band) > 4 { // more than 4 in a band: merge neighbours
			j, bestD := 0, math.Inf(1)
			for t := 0; t < len(band)-1; t++ {
				ga, gb := gmean(band[t]), gmean(band[t+1])
				// plain squared distance, unweighted (awnes.py band merge)
				d := awbase.PySum([]float64{
					sq(ga[0] - gb[0]), sq(ga[1] - gb[1]), sq(ga[2] - gb[2]),
				})
				if d < bestD {
					j, bestD = t, d
				}
			}
			merged := append(append([]int(nil), band[j]...), band[j+1]...)
			band = append(band[:j], append([][]int{merged}, band[j+2:]...)...)
		}
		bands[bi] = band
		for pi, g := range band {
			slots[[2]int{pi, bi + 1}] = g
			for _, c := range g {
				lut[c] = (pi << 6) | (bi + 1)
			}
		}
		for pi := len(band); pi < 4; pi++ { // empty slot: borrow the band's last
			if len(band) > 0 {
				slots[[2]int{pi, bi + 1}] = band[len(band)-1]
			}
		}
	}
	for _, c := range black {
		lut[c] = 0
	}
	// Dither: a VM colour between two colours of its palette is drawn as a
	// checkerboard of the two (lut2 = second index).
	for c := 0; c < 16; c++ {
		lut2[c] = lut[c] & 3
	}
	slotRGB := func(pi, ii int) (awbase.RGB, bool) {
		if ii == 0 {
			return awbase.RGB{0, 0, 0}, true
		}
		mem, ok := slots[[2]int{pi, ii}]
		if !ok || len(mem) == 0 {
			return awbase.RGB{}, false
		}
		return gmean(mem), true
	}
	for c := 0; c < 16; c++ {
		pi, ii := lut[c]>>6, lut[c]&3
		if blackSet[c] || ii == 0 {
			continue
		}
		base, ok := slotRGB(pi, ii)
		if !ok {
			continue
		}
		bestE, bestA, bestB := errF(mean[c], base), ii, ii
		for a := 0; a < 4; a++ {
			for b := a + 1; b < 4; b++ {
				ra, oka := slotRGB(pi, a)
				rb, okb := slotRGB(pi, b)
				if !oka || !okb {
					continue
				}
				var mix awbase.RGB
				for i := 0; i < 3; i++ {
					mix[i] = (ra[i] + rb[i]) / 2
				}
				e := errF(mean[c], mix)*1.6 + 400 // dither only when clearly closer
				if e < bestE {
					bestE, bestA, bestB = e, a, b
				}
			}
		}
		lut[c] = (pi << 6) | bestA
		lut2[c] = bestB
	}
	for p := 0; p < 32; p++ {
		cols := [16]int{}
		for i := range cols {
			cols[i] = 0x0F
		}
		for pi := 0; pi < 4; pi++ {
			for ii := 0; ii < 4; ii++ {
				mem, ok := slots[[2]int{pi, ii}]
				if !ok || len(mem) == 0 {
					continue
				}
				var avg awbase.RGB
				for i := 0; i < 3; i++ {
					s := 0.0
					for _, c := range mem {
						s += pals[p][c][i]
					}
					avg[i] = s / float64(len(mem))
				}
				cols[pi*4+ii] = nearestNes(avg)
			}
		}
		nes[p] = cols
	}
	return lut, lut2, nes, mean
}
