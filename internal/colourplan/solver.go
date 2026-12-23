package colourplan

import (
	"math"
	"sort"

	"github.com/tonym128/another-nes-go/internal/awbase"
	"github.com/tonym128/another-nes-go/internal/awvm"
	"github.com/tonym128/another-nes-go/internal/ordmap"
)

const (
	maxSets   = 160
	staleCost = 160.0
	black     = 16 // the backdrop colour in a plan: always black
)

func sq(v float64) float64 { return v * v }

func cdist(a, b awbase.RGB) float64 {
	return math.Sqrt(3*sq(a[0]-b[0]) + 4*sq(a[1]-b[1]) + 2*sq(a[2]-b[2]))
}

// Plan is one VM palette's colour plan for the runtime. Slot holds the VM
// colour each palette shows at each index; index 0 of every row is the
// backdrop (there is no "empty" in a finished plan).
type Plan struct {
	Backdrop int
	Idx      [16]int
	Slot     [4][4]int
	Home     [16]int
	Nxt      [4][16]int
	Cost     float64
	Pres     [16]float64
}

// Mem: the palettes holding colour c at one of their three indices.
func (p *Plan) Mem(c int) []int {
	var out []int
	for k := 0; k < 4; k++ {
		for i := 1; i <= 3; i++ {
			if p.Slot[k][i] == c {
				out = append(out, k)
				break
			}
		}
	}
	return out
}

// staleEnt: colour c shown at index i in the palettes ks, with weight w.
type staleEnt struct {
	Idx int
	Ks  []int
	W   float64
}

type colorSet struct {
	colors []int
	w      float64
}

// Solver solves one VM palette's plan: rgb[16], the profile stats, zero
// (colours that are black in the part: always the backdrop index) and stale
// (how a plan already made shows a colour in a picture the two palettes
// share).
type Solver struct {
	rgb   [16]awbase.RGB
	zero  map[int]bool
	sets  []colorSet
	pres  [16]float64
	stale *ordmap.Map[int, staleEnt]
	used  []int
	inUse [16]bool
	D     [17][17]float64
	dynBG bool
}

func (s *Solver) staleW(c int) float64 {
	if e, ok := s.stale.Get(c); ok {
		return e.W
	}
	return 0
}

// NewSolver builds the solver for one palette.
// weight: VM colours that count for more (may be nil).
func NewSolver(rgb [16]awbase.RGB, stats *awvm.Stats, zero []int, stale *ordmap.Map[int, staleEnt], weight map[int]float64) *Solver {
	s := &Solver{rgb: rgb, zero: map[int]bool{}, stale: stale}
	for _, c := range zero {
		s.zero[c] = true
	}
	var tileVals []float64
	for _, k := range stats.Tiles.Keys() {
		v, _ := stats.Tiles.Get(k)
		tileVals = append(tileVals, v)
	}
	tot := awbase.PySum(tileVals)
	if tot == 0 {
		tot = 1.0
	}
	type tileEnt struct {
		m int
		w float64
	}
	var ents []tileEnt
	for _, k := range stats.Tiles.Keys() {
		v, _ := stats.Tiles.Get(k)
		ents = append(ents, tileEnt{k, v})
	}
	sort.SliceStable(ents, func(i, j int) bool { return ents[i].w > ents[j].w })
	keep, acc := 0, 0.0
	for _, e := range ents {
		if len(s.sets) >= maxSets || acc > 0.998*tot {
			break
		}
		var colors []int
		for c := 0; c < 16; c++ {
			if e.m>>c&1 != 0 {
				colors = append(colors, c)
			}
		}
		s.sets = append(s.sets, colorSet{colors, e.w / tot})
		acc += e.w
		keep++
	}
	_ = keep
	// small details (a face, a light) matter more than their area says
	sqrts := make([]float64, len(s.sets))
	for i, cs := range s.sets {
		sqrts[i] = math.Sqrt(cs.w)
	}
	for i, cs := range s.sets {
		for _, c := range cs.colors {
			if w := weight[c]; w > 0 {
				sqrts[i] *= w
			}
		}
	}
	norm := awbase.PySum(sqrts)
	if norm == 0 {
		norm = 1.0
	}
	for i := range s.sets {
		s.sets[i].w = sqrts[i] / norm
		for _, c := range s.sets[i].colors {
			s.pres[c] += s.sets[i].w
		}
	}
	for _, c := range stale.Keys() {
		e, _ := stale.Get(c)
		stale.Set(c, staleEnt{e.Idx, e.Ks, e.W / 64.0 / tot})
	}
	// used: sorted by -pres then -stale weight, ties by colour (range order)
	order := make([]int, 16)
	for c := range order {
		order[c] = c
	}
	sort.SliceStable(order, func(i, j int) bool {
		ci, cj := order[i], order[j]
		if -s.pres[ci] != -s.pres[cj] {
			return -s.pres[ci] < -s.pres[cj]
		}
		return -s.staleW(ci) < -s.staleW(cj)
	})
	for _, c := range order {
		if s.pres[c] > 0.0005 || s.staleW(c) > 1e-6 {
			s.used = append(s.used, c)
			s.inUse[c] = true
		}
	}
	// colour 16 stands for the backdrop: black. Add an upward-only
	// NES-quantised clash term so the solver sees when two nearby VM shades
	// map to clashing 2C02 colours.
	ext := make([]awbase.RGB, 17)
	copy(ext, s.rgb[:])
	ext[16] = awbase.RGB{0, 0, 0}
	var qrgb [17]awbase.RGB
	for c := 0; c < 16; c++ {
		i := NesChoices(s.rgb[c], 0.7)[0].I
		qrgb[c] = awbase.RGB{
			float64(awbase.NESRGB[i][0]),
			float64(awbase.NESRGB[i][1]),
			float64(awbase.NESRGB[i][2]),
		}
	}
	qrgb[16] = awbase.RGB{0, 0, 0}
	for a := 0; a < 17; a++ {
		for b := 0; b < 17; b++ {
			d := cdist(ext[a], ext[b])
			extra := cdist(qrgb[a], qrgb[b]) - d
			if extra < 0 {
				extra = 0
			}
			s.D[a][b] = d + 0.45*extra
			if tune.Power != 1 {
				s.D[a][b] = 100 * math.Pow(s.D[a][b]/100, tune.Power)
			}
		}
	}
	return s
}

func (s *Solver) fills(b int, idx [16]int) [4]int {
	fill := [4]int{b, b, b, b}
	for i := 1; i <= 3; i++ {
		for _, c := range s.used {
			if idx[c] == i && c != b {
				fill[i] = c
				break
			}
		}
	}
	return fill
}

type solveState struct {
	b    int
	idx  [16]int
	slot [4][4]int
	fill [4]int
}

func (s *Solver) shown(st solveState, c, k int) int {
	i := st.idx[c]
	if i == 0 {
		return st.b
	}
	o := st.slot[k][i]
	if o < 0 {
		return st.fill[i]
	}
	return o
}

func (s *Solver) cost(b int, idx [16]int, slot [4][4]int) float64 {
	fill := s.fills(b, idx)
	total := 0.0
	for _, cs := range s.sets {
		best := math.Inf(1)
		for k := 0; k < 4; k++ {
			sum := 0.0
			for _, c := range cs.colors {
				i := idx[c]
				if i == 0 {
					sum += s.D[c][b]
				} else {
					o := slot[k][i]
					if o < 0 {
						o = fill[i]
					}
					sum += s.D[c][o]
				}
			}
			if sum < best {
				best = sum
				if sum == 0.0 {
					break
				}
			}
		}
		total += cs.w * best
	}
	for _, c := range s.stale.Keys() {
		e, _ := s.stale.Get(c)
		if idx[c] != e.Idx {
			total += e.W * staleCost * 2
		} else if e.Idx != 0 && len(e.Ks) > 0 {
			cnt := 0
			for _, k := range e.Ks {
				if slot[k][e.Idx] != c {
					cnt++
				}
			}
			total += e.W * staleCost * float64(cnt) / float64(len(e.Ks))
		}
	}
	// penalise prominent orphan colours whose index holds clashing stand-ins
	// across the 4 palettes (prevents 8x8 checkerboard blocks on large areas)
	for _, c := range s.used {
		i := idx[c]
		if i == 0 || s.pres[c] < 0.01 {
			continue
		}
		held := false
		for k := 0; k < 4; k++ {
			if slot[k][i] == c {
				held = true
			}
		}
		if held {
			continue
		}
		var st [4]int
		for k := 0; k < 4; k++ {
			if slot[k][i] < 0 {
				st[k] = fill[i]
			} else {
				st[k] = slot[k][i]
			}
		}
		mx := s.D[c][st[0]]
		for _, o := range st[1:] {
			if s.D[c][o] > mx {
				mx = s.D[c][o]
			}
		}
		total += s.pres[c] * 0.25 * mx
	}
	return total
}

// greedy builds a first plan: stale placements first, then the used colours
// one at a time at their cheapest index/slot.
func (s *Solver) greedy(b int, warm *Plan) intAndSlot {
	idx := [16]int{}
	slot := [4][4]int{}
	for k := 0; k < 4; k++ {
		for i := 0; i < 4; i++ {
			slot[k][i] = -1
		}
	}
	if warm != nil {
		idx = warm.Idx
		for k := 0; k < 4; k++ {
			for i := 1; i <= 3; i++ {
				o := warm.Slot[k][i]
				if o < 16 && (s.pres[o] > 0 || s.hasStale(o)) {
					slot[k][i] = o
				}
			}
		}
	}
	for _, c := range s.stale.Keys() {
		e, _ := s.stale.Get(c)
		if c != b && e.Idx != 0 {
			idx[c] = e.Idx
			for _, k := range e.Ks {
				if slot[k][e.Idx] < 0 {
					slot[k][e.Idx] = c
				}
			}
		}
	}
	for _, c := range s.used {
		if c == b || s.zero[c] {
			continue
		}
		inSlot := false
		for k := 0; k < 4 && !inSlot; k++ {
			for i := 0; i < 4; i++ {
				if slot[k][i] == c {
					inSlot = true
					break
				}
			}
		}
		if inSlot {
			continue
		}
		bestCost := math.Inf(1)
		bestI, bestK := 1, -1
		for i := 1; i <= 3; i++ {
			idx2 := idx
			idx2[c] = i
			if v := s.cost(b, idx2, slot); v < bestCost {
				bestCost, bestI, bestK = v, i, -1
			}
			for k := 0; k < 4; k++ {
				if slot[k][i] < 0 {
					s2 := slot
					s2[k][i] = c
					if v := s.cost(b, idx2, s2); v < bestCost {
						bestCost, bestI, bestK = v, i, k
					}
				}
			}
		}
		idx[c] = bestI
		if bestK >= 0 {
			slot[bestK][bestI] = c
		}
	}
	for c := 0; c < 16; c++ {
		if s.zero[c] || c == b {
			idx[c] = 0
		} else if !s.inUse[c] {
			near, bestD := -1, 0.0
			for _, u := range s.used {
				if near < 0 || s.D[c][u] < bestD {
					near, bestD = u, s.D[c][u]
				}
			}
			if near != b {
				idx[c] = idx[near]
			} else {
				idx[c] = 0
			}
		}
	}
	return intAndSlot{idx: idx, slot: slot}
}

// intAndSlot is greedy's return (b is always the backdrop).
type intAndSlot struct {
	idx  [16]int
	slot [4][4]int
}

func (s *Solver) hasStale(c int) bool { _, ok := s.stale.Get(c); return ok }

// climb hill-climbs idx/slot from a start, taking the first improving move.
func (s *Solver) climb(b int, idx [16]int, slot [4][4]int) (float64, int, [16]int, [4][4]int) {
	cur := s.cost(b, idx, slot)
	type move struct {
		idx  [16]int
		slot [4][4]int
	}
	for iter := 0; iter < 8; iter++ {
		improved := false
		for _, c := range s.used {
			if c == b || s.zero[c] {
				continue
			}
			var moves []move
			i0 := idx[c]
			if i0 != 0 {
				for k := 0; k < 4; k++ {
					s2 := slot
					if slot[k][i0] == c {
						s2[k][i0] = -1
					} else {
						s2[k][i0] = c
					}
					moves = append(moves, move{idx, s2})
				}
			}
			for i := 0; i <= 3; i++ {
				if i == i0 {
					continue
				}
				idx2 := idx
				idx2[c] = i
				s2 := slot
				for k := 0; k < 4; k++ {
					for j := 0; j < 4; j++ {
						if s2[k][j] == c {
							s2[k][j] = -1
						}
					}
				}
				moves = append(moves, move{idx2, s2})
				if i != 0 {
					for k := 0; k < 4; k++ {
						s3 := s2
						s3[k][i] = c
						moves = append(moves, move{idx2, s3})
					}
				}
			}
			for _, d := range s.used {
				if d == b || d <= c || s.zero[d] {
					continue
				}
				idx2 := idx
				idx2[c], idx2[d] = idx[d], idx[c]
				s2 := slot
				for k := 0; k < 4; k++ {
					for j := 0; j < 4; j++ {
						o := s2[k][j]
						if o == c {
							s2[k][j] = d
						} else if o == d {
							s2[k][j] = c
						}
					}
				}
				moves = append(moves, move{idx2, s2})
			}
			for _, mv := range moves {
				v := s.cost(b, mv.idx, mv.slot)
				if v < cur-1e-9 {
					cur, idx, slot = v, mv.idx, mv.slot
					improved = true
					break
				}
			}
		}
		if !improved {
			break
		}
	}
	return cur, b, idx, slot
}

type cand struct {
	cost float64
	b    int
	idx  [16]int
	slot [4][4]int
}

// Solve: the greedy+climb candidate, plus (cold starts only) three
// brightness-band candidates; best cost wins, first on ties.
func (s *Solver) Solve(warm *Plan) *Plan {
	if len(s.used) == 0 {
		empty := [4][4]int{}
		for k := 0; k < 4; k++ {
			for i := 0; i < 4; i++ {
				empty[k][i] = -1
			}
		}
		return s.finish(black, [16]int{}, empty)
	}
	g := s.greedy(black, warm)
	c0, b0, idx, slot := s.climb(black, g.idx, g.slot)
	cands := []cand{{c0, b0, idx, slot}}
	// Try the top 4 most-present dark/mid colours as candidate $3F00 backdrops
	// when enabled (intro Part 16001) and pure black isn't a major part of the
	// scene. Gameplay parts (16002+) keep pure black $0F at $3F00 so black
	// hazards/actors (leeches, beast, guards) and bright planets never darken.
	blackPres := 0.0
	for c := range s.zero {
		if s.pres[c] > blackPres {
			blackPres = s.pres[c]
		}
	}
	bList := []int{}
	if s.dynBG && blackPres < 0.15 {
		for _, c := range s.used {
			if c == black || s.zero[c] || len(bList) >= 4 {
				continue
			}
			if s.pres[c] >= 0.30 && awbase.Lum(s.rgb[c]) < 140 {
				bList = append(bList, c)
			}
		}
	}
	for _, bc := range bList {
		savedZero := s.zero
		s.zero = map[int]bool{}
		gb := s.greedy(bc, nil)
		cb, bb, ib, sb := s.climb(bc, gb.idx, gb.slot)
		s.zero = savedZero
		if cb < c0*0.82 {
			cands = append(cands, cand{cb, bb, ib, sb})
		}
	}
	if warm == nil && s.stale.Len() == 0 {
		var act []int
		for _, c := range s.used {
			if c != black && !s.zero[c] {
				act = append(act, c)
			}
		}
		byLum := append([]int(nil), act...)
		sort.SliceStable(byLum, func(i, j int) bool {
			return awbase.Lum(s.rgb[byLum[i]]) < awbase.Lum(s.rgb[byLum[j]])
		})
		n := len(byLum)
		for _, pair := range [][2]int{
			{n / 3, 2 * n / 3},
			{max(1, n/4), 2 * n / 3},
			{n / 2, max(n/2+1, 3*n/4)},
		} {
			s1, s2 := pair[0], pair[1]
			idx := [16]int{}
			slot := [4][4]int{}
			for k := 0; k < 4; k++ {
				for i := 0; i < 4; i++ {
					slot[k][i] = -1
				}
			}
			for r, c := range byLum {
				if r < s1 {
					idx[c] = 1
				} else if r < s2 {
					idx[c] = 2
				} else {
					idx[c] = 3
				}
			}
			for _, c := range act {
				i := idx[c]
				bestCost := s.cost(black, idx, slot)
				bestK := -1
				for k := 0; k < 4; k++ {
					if slot[k][i] < 0 {
						s2b := slot
						s2b[k][i] = c
						if v := s.cost(black, idx, s2b); v < bestCost {
							bestCost, bestK = v, k
						}
					}
				}
				if bestK >= 0 {
					slot[bestK][i] = c
				}
			}
			c, _, idx, slot := s.climb(black, idx, slot)
			cands = append(cands, cand{c, black, idx, slot})
		}
	}
	best := cands[0]
	for _, cd := range cands[1:] {
		if cd.cost < best.cost {
			best = cd
		}
	}
	return s.finish(best.b, best.idx, best.slot)
}

// finish turns a solved idx/slot into the runtime's plan (with fill values
// for the empty slots, home and next-palette tables).
func (s *Solver) finish(b int, idx [16]int, slot [4][4]int) *Plan {
	p := &Plan{Backdrop: b, Idx: idx}
	fill := s.fills(b, idx)
	for k := 0; k < 4; k++ {
		p.Slot[k][0] = b
		for i := 1; i <= 3; i++ {
			if slot[k][i] >= 0 {
				p.Slot[k][i] = slot[k][i]
			} else {
				p.Slot[k][i] = fill[i]
			}
		}
	}
	if len(s.used) > 0 {
		p.Cost = s.cost(b, idx, slot)
	}
	p.Pres = s.pres
	st := solveState{b, idx, slot, fill}
	for c := 0; c < 16; c++ {
		score := [4]float64{}
		for _, cs := range s.sets {
			if containsInt(cs.colors, c) {
				for k := 0; k < 4; k++ {
					terms := make([]float64, len(cs.colors))
					for i, d := range cs.colors {
						terms[i] = s.D[d][s.shown(st, d, k)]
					}
					score[k] -= cs.w * awbase.PySum(terms)
				}
			}
		}
		var mem []int
		for k := 0; k < 4; k++ {
			if idx[c] != 0 && slot[k][idx[c]] == c {
				mem = append(mem, k)
			}
		}
		if len(mem) == 0 {
			mem = []int{0, 1, 2, 3}
		}
		// max by (score, -k), first maximum in iteration order
		bestK := mem[0]
		for _, k := range mem[1:] {
			if score[k] > score[bestK] || (score[k] == score[bestK] && -k > -bestK) {
				bestK = k
			}
		}
		p.Home[c] = bestK
	}
	for c := 0; c < 16; c++ {
		var totTerms []float64
		for _, cs := range s.sets {
			if containsInt(cs.colors, c) {
				totTerms = append(totTerms, cs.w)
			}
		}
		tot := awbase.PySum(totTerms)
		if tot == 0 {
			tot = 1.0
		}
		co := [16]float64{}
		for d := 0; d < 16; d++ {
			var coTerms []float64
			for _, cs := range s.sets {
				if containsInt(cs.colors, c) && containsInt(cs.colors, d) {
					coTerms = append(coTerms, cs.w)
				}
			}
			co[d] = awbase.PySum(coTerms) / tot
		}
		for k := 0; k < 4; k++ {
			var good []int
			for d := 0; d < 16; d++ {
				if d != c && co[d] > 0 && s.shown(st, d, k) == d {
					good = append(good, d)
				}
			}
			val := func(k2 int) float64 {
				v := s.D[c][s.shown(st, c, k2)]
				terms := make([]float64, len(good))
				for i, d := range good {
					terms[i] = co[d] * s.D[d][s.shown(st, d, k2)]
				}
				v += awbase.PySum(terms)
				if k2 == k {
					v -= 0.5
				}
				return v
			}
			bestK2, bestV := 0, val(0)
			for k2 := 1; k2 < 4; k2++ {
				if v := val(k2); v < bestV {
					bestV, bestK2 = v, k2
				}
			}
			p.Nxt[k][c] = bestK2
		}
	}
	return p
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
