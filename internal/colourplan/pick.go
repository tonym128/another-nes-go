package colourplan

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/tonym128/another-nes-go/internal/awbase"
	"github.com/tonym128/another-nes-go/internal/awvm"
	"github.com/tonym128/another-nes-go/internal/ordmap"
)

func lin(c float64) float64 {
	c /= 255
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func oklab(rgb awbase.RGB) (l, a, b float64) {
	r, g, bb := lin(rgb[0]), lin(rgb[1]), lin(rgb[2])
	l = 0.4122214708*r + 0.5363325363*g + 0.0514459929*bb
	m := 0.2119034982*r + 0.6806995451*g + 0.1073969566*bb
	s := 0.0883024619*r + 0.2817188376*g + 0.6299787005*bb
	l = math.Copysign(math.Pow(math.Abs(l), 1.0/3.0), l)
	m = math.Copysign(math.Pow(math.Abs(m), 1.0/3.0), m)
	s = math.Copysign(math.Pow(math.Abs(s), 1.0/3.0), s)
	return 0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s
}

// nesLab: the Oklab of every NES colour a plan may pick (plus 0x0F), in
// ascending index order — the Python NES_LAB dict's iteration order.
var (
	nesLab    [64][3]float64
	nesLabOrd []int
)

func init() { measure() }

// measure works out nesLab for the palette in use.
func measure() {
	nesLabOrd = nil
	set := map[int]bool{}
	for _, i := range awbase.NESChoices {
		set[i] = true
	}
	set[0x0F] = true
	for i := 0; i < 64; i++ {
		if set[i] {
			l, a2, b2 := oklab(awbase.RGB{
				float64(awbase.NESRGB[i][0]),
				float64(awbase.NESRGB[i][1]),
				float64(awbase.NESRGB[i][2]),
			})
			nesLab[i] = [3]float64{l, a2, b2}
			nesLabOrd = append(nesLabOrd, i)
		}
	}
}

const (
	warmLo    = -0.3
	warmHi    = 1.6 // Oklab hue (radians) of reds, oranges and yellows
	warmExtra = 0.33
	// orphanMin is the share of a palette's showing an unheld colour must have
	orphanMin = 0.01
)

type choice struct {
	D float64
	I int
}

// NesChoices: NES colours for an RGB colour, best first — perceptual (Oklab)
// distance with lightness weighed a little less than hue, a coloured source
// kept away from greys, and a muted warm source matched to a stronger
// colour of the same hue. tools/colourplan.py nes_choices.
func NesChoices(rgb awbase.RGB, wl float64) []choice {
	L, a, b := oklab(rgb)
	C := math.Hypot(a, b)
	h := math.Atan2(b, a)
	warm := C > 0.025 && warmLo < h && h < warmHi
	out := make([]choice, 0, len(nesLabOrd))
	for _, i := range nesLabOrd {
		L2, a2, b2 := nesLab[i][0], nesLab[i][1], nesLab[i][2]
		C2 := math.Hypot(a2, b2)
		if warm && C2 > C && math.Abs(awbase.PMod(math.Atan2(b2, a2)-h+math.Pi, 2*math.Pi)-math.Pi) < 0.6 {
			// a muted warm colour: the 2C02 has few muted warm tones, and a
			// grey reads as wrong where a stronger colour of the same hue
			// reads as right, so its extra chroma counts at a third
			k := (C + (C2-C)*warmExtra) / C2
			a2, b2 = a2*k, b2*k
		}
		d := sq(wl*(L-L2)) + sq(a-a2) + sq(b-b2)
		if L > 0.3 && C > 0.02 && C2 < C*0.5 {
			d += 1.5 * sq(C-C2)
		}
		out = append(out, choice{d, i})
	}
	// Python sorts (d, i) tuples: distance first, then index
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].D != out[j].D {
			return out[i].D < out[j].D
		}
		return out[i].I < out[j].I
	})
	if awbase.NESRGB[out[0].I] == [3]int{0, 0, 0} {
		out[0].I = 0x0F
	}
	return out
}

// NesColours: the plan's VM colours -> NES colours, one each (the same in
// every palette), keeping colours that share a palette apart where a near
// second choice allows it. tools/colourplan.py nes_colours.
func NesColours(plan *Plan, rgb [16]awbase.RGB) [16]int {
	// placed: the VM colours some palette slot shows (Python's int set
	// iterates ascending for small ints)
	placedSet := map[int]bool{}
	for k := 0; k < 4; k++ {
		for i := 0; i < 4; i++ {
			if plan.Slot[k][i] != black {
				placedSet[plan.Slot[k][i]] = true
			}
		}
	}
	var placed []int
	for c := 0; c < 16; c++ {
		if placedSet[c] {
			placed = append(placed, c)
		}
	}
	sort.SliceStable(placed, func(i, j int) bool {
		return plan.Pres[placed[i]] > plan.Pres[placed[j]]
	})
	together := map[int]map[int]bool{}
	for _, c := range placed {
		together[c] = map[int]bool{}
	}
	for k := 0; k < 4; k++ {
		setK := map[int]bool{}
		for _, c := range plan.Slot[k] {
			if c != black {
				setK[c] = true
			}
		}
		for _, c := range placed {
			if !setK[c] {
				continue // Python only updates colours the slot itself holds
			}
			for d := 0; d < 16; d++ {
				if setK[d] && d != c {
					together[c][d] = true
				}
			}
		}
	}
	pick := map[int]int{}
	for _, c := range placed {
		ch0 := NesChoices(rgb[c], 0.7)
		first := ch0[0].I
		var clash []int
		for d := 0; d < 16; d++ {
			if together[c][d] {
				if pv, ok := pick[d]; ok && pv == first && rgb[d] != rgb[c] {
					clash = append(clash, d)
				}
			}
		}
		if len(clash) == 0 {
			pick[c] = first
			continue
		}
		// taken by a colour it shares a palette with: the nearest other NES
		// colour of much the same hue, lighter or darker as the VM colour is
		taken := map[int]bool{}
		for d := 0; d < 16; d++ {
			if together[c][d] {
				if pv, ok := pick[d]; ok && rgb[d] != rgb[c] {
					taken[pv] = true
				}
			}
		}
		lc, ld := awbase.Lum(rgb[c]), awbase.Lum(rgb[clash[0]])
		lx := nesLab[first][0]
		L, a, b := oklab(rgb[c])
		hue := math.Atan2(b, a)
		chroma := math.Hypot(a, b)
		sameHue := func(i int) bool {
			a2, b2 := nesLab[i][1], nesLab[i][2]
			if chroma < 0.03 {
				return math.Hypot(a2, b2) < 0.06
			}
			dh := math.Abs(awbase.PMod(math.Atan2(b2, a2)-hue+math.Pi, 2*math.Pi) - math.Pi)
			C2 := math.Hypot(a2, b2)
			return dh < 0.45 && 0.02 < C2 && C2 < max(chroma*1.8, 0.06)
		}
		d0 := ch0[0].D
		var alt []choice
		for _, ch := range ch0 {
			if !taken[ch.I] && sameHue(ch.I) &&
				math.Abs(nesLab[ch.I][0]-L) < 0.16 && ch.D < d0*4+0.004 {
				alt = append(alt, ch)
			}
		}
		var side []choice
		for _, ch := range alt {
			if (nesLab[ch.I][0] > lx) == (lc > ld) {
				side = append(side, ch)
			}
		}
		if len(side) == 0 {
			// Sparse dark/muted end of the 2C02 palette: relax hue/chroma so
			// distinct colours in the same sub-palette don't collapse to the
			// exact same NES colour.
			nearHue := func(i int) bool {
				a2, b2 := nesLab[i][1], nesLab[i][2]
				C2 := math.Hypot(a2, b2)
				if C2 < 0.05 {
					return true
				}
				if chroma < 0.04 {
					return false
				}
				dh := math.Abs(awbase.PMod(math.Atan2(b2, a2)-hue+math.Pi, 2*math.Pi) - math.Pi)
				return dh < 0.50
			}
			var alt2 []choice
			for _, ch := range ch0 {
				if !taken[ch.I] && nearHue(ch.I) &&
					math.Abs(nesLab[ch.I][0]-L) < 0.28 && ch.D < d0*8+0.03 {
					alt2 = append(alt2, ch)
				}
			}
			for _, ch := range alt2 {
				if (nesLab[ch.I][0] > lx) == (lc > ld) {
					side = append(side, ch)
				}
			}
			if len(side) == 0 {
				side = alt2
			}
		}
		if len(side) > 0 {
			pick[c] = side[0].I
		} else {
			pick[c] = first
		}
	}
	// A colour that no palette holds shows, in each tile, as whatever that
	// tile's palette has at its index; where those stand-ins are near colours
	// that never share a palette, give them one NES colour so the orphan
	// reads as one flat area.
	for i := 1; i <= 3; i++ {
		var orphans []int
		for c := 0; c < 16; c++ {
			if plan.Idx[c] == i && len(plan.Mem(c)) == 0 && plan.Pres[c] > orphanMin {
				orphans = append(orphans, c)
			}
		}
		standSet := map[int]bool{}
		for k := 0; k < 4; k++ {
			if plan.Slot[k][i] != black {
				standSet[plan.Slot[k][i]] = true
			}
		}
		var stand []int
		for c := 0; c < 16; c++ {
			if standSet[c] {
				stand = append(stand, c)
			}
		}
		if len(orphans) == 0 {
			continue
		}
		distinct := map[int]bool{}
		for _, c := range stand {
			distinct[pick[c]] = true
		}
		if len(distinct) < 2 {
			continue
		}
		shared := false
		for _, c := range stand {
			for _, d := range stand {
				if d != c && together[c][d] {
					shared = true
				}
			}
		}
		if shared {
			continue
		}
		mx := 0.0
		for _, c := range stand {
			for _, d := range stand {
				if v := cdist(rgb[c], rgb[d]); v > mx {
					mx = v
				}
			}
		}
		if mx > tune.Merge {
			continue
		}
		group := append(append([]int(nil), stand...), orphans...)
		ws := make([]float64, len(group))
		for i2, c := range group {
			ws[i2] = plan.Pres[c] + 1e-6
		}
		wsum := awbase.PySum(ws)
		var avg awbase.RGB
		for j := 0; j < 3; j++ {
			terms := make([]float64, len(group))
			for i2, c := range group {
				terms[i2] = rgb[c][j] * ws[i2]
			}
			avg[j] = awbase.PySum(terms) / wsum
		}
		one := NesChoices(avg, 0.7)[0].I
		for _, c := range stand {
			pick[c] = one
		}
	}
	cols := [16]int{}
	for i := range cols {
		cols[i] = 0x0F
	}
	for k := 0; k < 4; k++ {
		for i := 0; i < 4; i++ {
			if plan.Slot[k][i] != black {
				cols[k*4+i] = pick[plan.Slot[k][i]]
			}
		}
	}
	return cols
}

// fmtX is Python's '%X' on a non-negative int.
func fmtX(v int) string { return fmt.Sprintf("%X", v) }

// PlanPart: {palette: Plan} for the palettes the profile saw, solved
// longest-shown first; a palette that shares a picture with one already
// solved shows that picture's colours the same way. used is the set of the
// part's resource numbers (nil allowed); log is optional.
func PlanPart(part int, pals [32][16]awbase.RGB, prof *awvm.Profile, zero []int,
	log func(string, ...any), used map[int]bool) map[int]*Plan {
	var seen []int
	seenSet := map[int]bool{}
	for _, key := range prof.Pals.Keys() {
		if key.Part != part {
			continue
		}
		st, _ := prof.Pals.Get(key)
		var tileVals []float64
		for _, m := range st.Tiles.Keys() {
			v, _ := st.Tiles.Get(m)
			tileVals = append(tileVals, v)
		}
		if awbase.PySum(tileVals) > 0 {
			seen = append(seen, key.Pal)
			seenSet[key.Pal] = true
		}
	}
	// palettes the bytecode sets that the profile never saw showing: plan
	// them from their colours alone rather than leave them to the part-wide
	// plan
	candSet := map[int]bool{}
	var cand []int
	for q := range used {
		p := q & 31
		if !candSet[p] {
			candSet[p] = true
			cand = append(cand, p)
		}
	}
	sort.Ints(cand)
	for _, p := range cand {
		if seenSet[p] {
			continue
		}
		st := prof.Stats(part, p)
		st.Tiles = ordmap.New[int, float64]()
		for c := 0; c < 16; c++ {
			if awbase.Lum(pals[p][c]) >= 20 {
				st.Tiles.Set(1<<c, 1.0)
			}
		}
		st.Seconds = 1e-3
		if st.Tiles.Len() > 0 {
			seen = append(seen, p)
			seenSet[p] = true
		}
	}
	// order: the palette shown longest, then always the one sharing most of
	// its picture with one already done (a chain of fades follows its first)
	link := map[[2]int]float64{}
	for _, key := range prof.Stale.Keys() {
		if key.Part != part {
			continue
		}
		if !seenSet[key.Under] || !seenSet[key.Shown] {
			continue
		}
		per, _ := prof.Stale.Get(key)
		dstSec := 1e-6
		if st, ok := prof.Pals.Get(awvm.PartPal{Part: part, Pal: key.Shown}); ok {
			dstSec = max(st.Seconds, 1e-6)
		}
		f := awbase.PySum(per) / (float64(awvm.Area()) * dstSec)
		for _, pair := range [][2]int{{key.Under, key.Shown}, {key.Shown, key.Under}} {
			k := pair
			if f > link[k] {
				link[k] = f
			}
		}
	}
	// left is a set of small ints: Python iterates it ascending
	var order []int
	left := map[int]bool{}
	for _, p := range seen {
		left[p] = true
	}
	for len(left) > 0 {
		best, bestInner, bestSec := -1, 0.0, 0.0
		for p := 0; p < 32; p++ {
			if !left[p] {
				continue
			}
			inner := 0.0
			for _, q := range order {
				if v := link[[2]int{q, p}]; v > inner {
					inner = v
				}
			}
			sec := 0.0
			if st, ok := prof.Pals.Get(awvm.PartPal{Part: part, Pal: p}); ok {
				sec = st.Seconds
			}
			if best < 0 || inner > bestInner || (inner == bestInner && sec > bestSec) {
				best, bestInner, bestSec = p, inner, sec
			}
		}
		order = append(order, best)
		delete(left, best)
	}
	if tune.ByTime {
		sec := func(p int) float64 {
			st, _ := prof.Pals.Get(awvm.PartPal{Part: part, Pal: p})
			return st.Seconds
		}
		sort.Ints(order)
		sort.SliceStable(order, func(i, j int) bool { return sec(order[i]) > sec(order[j]) })
	}
	plans := map[int]*Plan{}
	for _, p := range order {
		stale := ordmap.New[int, staleEnt]()
		var warm *Plan
		wbest := 0.0
		for _, key := range prof.Stale.Keys() {
			if key.Part != part {
				continue
			}
			if key.Under != p && key.Shown != p {
				continue
			}
			other := key.Under
			if key.Under == p {
				other = key.Shown
			}
			sp, ok := plans[other]
			if !ok {
				continue
			}
			per, _ := prof.Stale.Get(key)
			for c := 0; c < 16; c++ {
				w := per[c]
				if w <= 0 {
					continue
				}
				i := sp.Idx[c]
				var ks []int
				if i != 0 {
					ks = sp.Mem(c)
				}
				if old, ok := stale.Get(c); ok {
					if tune.ByTime && old.W > w {
						i, ks = old.Idx, old.Ks
					}
					w += old.W
				}
				stale.Set(c, staleEnt{i, ks, w})
			}
			sumPer := awbase.PySum(per)
			if sumPer > wbest {
				warm, wbest = sp, sumPer
			}
		}
		// a colour black across the part can be bright under this palette
		// (a text screen's letters): only the ones dark here go to the backdrop
		var zp []int
		for _, c := range zero {
			if awbase.Lum(pals[p][c]) < 40 {
				zp = append(zp, c)
			}
		}
		st, _ := prof.Pals.Get(awvm.PartPal{Part: part, Pal: p})
		sv := NewSolver(pals[p], st, zp, stale, tune.weights(part))
		sv.dynBG = slices.Contains(tune.Coloured, part)
		plans[p] = sv.Solve(warm)
		if log != nil {
			pl := plans[p]
			row := ""
			for k := 0; k < 4; k++ {
				if k > 0 {
					row += " | "
				}
				cells := ""
				for i := 1; i <= 3; i++ {
					if i > 1 {
						cells += " "
					}
					cells += fmtX(pl.Slot[k][i])
				}
				row += cells
			}
			log("    palette %2d: backdrop %X, %s", p, pl.Backdrop, row)
		}
	}
	return plans
}
