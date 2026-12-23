package bake

import (
	"fmt"
	"sort"

	"github.com/tonym128/another-nes-go/internal/awbase"
	"github.com/tonym128/another-nes-go/internal/awvm"
)

// Part is one game part's bytecode with the polygon segments it draws from.
// Several parts may share a segment. Code and segment data are changed in
// place: a baked draw's offset leads to a 4-byte link ($01, bank | $80,
// address; $03 and the polygons' offset too for a zoom known only at run
// time) put where polygon data nothing decodes any more used to be.
type Part struct {
	PID         int
	Code        []byte
	Poly, Poly2 *Segment // Poly2 may be nil
}

// Segment is a polygon resource, padded to whole ROM banks (64 KB at most).
type Segment struct {
	Data  []byte
	Bank  int         // ROM bank its first byte is in
	Draws map[int]int // how often a trial run drew the shape at an offset (may be nil)
}

// Options limit and tune Link.
type Options struct {
	FirstBank int            // ROM bank number of the first baked data bank
	MaxBanks  int            // banks there is room for
	Merge     bool           // merge runs of fixed-position draws into one shape
	Exact     bool           // leave shapes alone that are drawn at variable positions (tests)
	Overlays  *awvm.Overlays // foregrounds to paint into their backdrops (may be nil)
}

// Result is the baked data and what was done.
type Result struct {
	Banks                [][]byte
	Shapes, Skipped      int // shapes (polygon trees) baked / left as they were
	Overlays             int // foreground draws, merged, that only repair what moved
	Draws, Merged, Runs  int // draw ops baked one by one / merged / into this many
	Bytes, Links, Blocks int
	InGaps               int // of Bytes, put where polygons were
}

type op struct {
	part    *Part
	pc, n   int
	seg     *Segment
	off     int
	x, y    int
	fixed   bool // position known
	zoom    int  // 64: 1:1
	varZoom bool // zoom from a variable: baked for 1:1, polygons otherwise
}

type root struct {
	seg *Segment
	off int
}

const (
	bankSize = awbase.Bank
	linkSize = 4
	refX     = 1024        // position variable draws are baked for: an even x, and
	refY     = 128 + 4*256 // a y in the middle of scale_y's rounding, far from 0
	opJump   = 0x07
	opKill   = 0x11
	opReturn = 0x05

	overlayLink = -2 // linkKey.raw of an overlay
)

// scan follows a part's bytecode: its draws in address order, and every
// address something jumps to.
func scan(p *Part) ([]op, map[int]bool) {
	code := p.Code
	seen, targets := map[int]bool{}, map[int]bool{0: true}
	todo := []int{0}
	var ops []op
	for len(todo) > 0 {
		pc := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for pc >= 0 && pc < len(code) && !seen[pc] {
			n, ok := awbase.InstrLen(code, pc)
			if !ok || pc+n > len(code) {
				break
			}
			seen[pc] = true
			c := code[pc]
			jump := func(o int) {
				t := awbase.Be16(code[pc+o : pc+o+2])
				targets[t] = true
				todo = append(todo, t)
			}
			switch {
			case c >= 0x40:
				ops = append(ops, decode(p, pc, n))
			case c == 0x04 || c == opJump:
				jump(1)
			case c == 0x08 || c == 0x09:
				jump(2)
			case c == 0x0A:
				jump(n - 2)
			}
			if c == opReturn || c == opJump || c == opKill {
				break
			}
			pc += n
		}
	}
	sort.Slice(ops, func(i, j int) bool { return ops[i].pc < ops[j].pc })
	return ops, targets
}

func decode(p *Part, pc, n int) op {
	b := p.Code[pc : pc+n]
	c := b[0]
	o := op{part: p, pc: pc, n: n, seg: p.Poly, fixed: true, zoom: 64}
	if c&0x80 != 0 {
		o.off = (int(c)<<8 | int(b[1])) << 1 & 0xFFFF
		o.x, o.y = int(b[2]), int(b[3])
		if o.y > 199 {
			o.x += o.y - 199
			o.y = 199
		}
		return o
	}
	o.off = awbase.Be16(b[1:3]) << 1 & 0xFFFF
	i := 3
	switch c & 0x30 {
	case 0x00:
		o.x = awbase.S16(awbase.Be16(b[i : i+2]))
		i += 2
	case 0x10:
		o.fixed = false
		i++
	default:
		o.x = int(b[i])
		if c&0x10 != 0 {
			o.x += 0x100
		}
		i++
	}
	switch c & 0x0C {
	case 0x00:
		o.y = awbase.S16(awbase.Be16(b[i : i+2]))
		i += 2
	case 0x04:
		o.fixed = false
		i++
	default:
		o.y = int(b[i])
		i++
	}
	switch c & 3 {
	case 1:
		o.varZoom = true
	case 2:
		o.zoom = int(b[i])
	case 3:
		o.seg = p.Poly2
	}
	return o
}

// flatten bakes a shape: at (x, y) for a fixed draw, else for any position.
func flatten(r root, zoom int, fixed bool, x, y int) ([]layer, bool) {
	w := &walker{seg: r.seg.Data, zoom: zoom, scale: hiMul}
	if fixed {
		w.scale, w.clip = scaleY, true
	} else {
		x, y = refX, refY
	}
	w.shape(r.off, x, y, -1, 0)
	return w.layers, !w.bad
}

// moved shifts layers so they count from the draw's scaled position.
func moved(ls []layer, dx, dy int) []layer {
	out := make([]layer, len(ls))
	for i, l := range ls {
		out[i].color = l.color
		out[i].spans = make([]span, len(l.spans))
		for k, s := range l.spans {
			out[i].spans[k] = span{s.y - dy, s.xl - dx, s.xr - dx}
		}
	}
	return out
}

// bakeOp is the baked bytes for one draw.
func bakeOp(o op) ([]byte, bool) {
	ls, ok := flatten(root{o.seg, o.off}, o.zoom, o.fixed, o.x, o.y)
	if !ok {
		return nil, false
	}
	if !o.fixed {
		ls = moved(trim(ls), refX>>1, hiMul(refY))
	} else {
		ls = moved(trim(ls), o.x>>1, scaleY(o.y))
	}
	b, ok := encode(ls)
	return b, ok && len(b) <= bankSize
}

// run is a group of fixed draws that follow one another.
type run struct {
	ops  []op
	data []byte
	over bool // an overlay
}

// runs finds the draws to merge: consecutive, fixed, at a known zoom, from baked
// shapes, with no jump into them after the first.
// Overlays (over) only merge with one another; extra gives the draws to paint
// with a fixed one. Those, and overlays, make a run even alone.
func runs(ops []op, targets map[int]bool, baked, over func(op) bool, extra func(op) []op) (out []run, failed []op) {
	var cur []op
	flush := func() {
		for len(cur) > 1 || len(cur) == 1 && (over(cur[0]) || len(extra(cur[0])) > 0) {
			n := len(cur)
			var data []byte
			isOver, least := over(cur[0]), 2
			if isOver || len(extra(cur[0])) > 0 {
				least = 1
			}
			for ; n >= least; n-- {
				var ls []layer
				add := func(o op) {
					l, _ := flatten(root{o.seg, o.off}, o.zoom, true, o.x, o.y)
					ls = append(ls, l...)
				}
				for _, o := range cur[:n] {
					add(o)
					for _, e := range extra(o) {
						add(e)
					}
				}
				enc := encode
				if isOver {
					enc = encodeOverlay
				}
				if b, ok := enc(trim(ls)); ok && len(b) <= bankSize {
					data = b
					break
				}
			}
			if n < least {
				if least == 1 {
					failed = append(failed, cur[0])
				}
				cur = cur[1:]
				continue
			}
			out = append(out, run{append([]op(nil), cur[:n]...), data, isOver})
			cur = cur[n:]
		}
		cur = nil
	}
	for _, o := range ops {
		ok := o.fixed && !o.varZoom && baked(o)
		if len(cur) > 0 {
			last := cur[len(cur)-1]
			if !ok || targets[o.pc] || last.pc+last.n != o.pc || over(last) != over(o) {
				flush()
			}
		}
		if ok {
			cur = append(cur, o)
		}
	}
	flush()
	return out, failed
}

// gap is a run of polygon bytes nothing reads any more, within one bank.
type gap struct {
	seg      *Segment
	from, to int
}

type packer struct {
	first, max int
	gaps       []gap
	fill       []func() // writes to gaps, once everything is known to fit
	banks      [][]byte
	at         map[string][2]int
	bytes      int
	inGaps     int
}

// addGaps offers a segment's unread bytes, except the first `reserve` of
// them (for links), which it leaves unmarked in used.
func (k *packer) addGaps(s *Segment, used []bool, reserve int) {
	for a := 0; a < len(used); {
		if used[a] {
			a++
			continue
		}
		b := a
		for b < len(used) && !used[b] && b/bankSize == a/bankSize {
			b++
		}
		if n := min(b-a, reserve); n > 0 {
			reserve -= n
			a += n
		}
		if b-a >= 16 {
			k.gaps = append(k.gaps, gap{s, a, b})
			for i := a; i < b; i++ {
				used[i] = true
			}
		}
		a = b
	}
}

// put places a block once: in the gap it fits closest, else in a new bank.
func (k *packer) put(b []byte) ([2]int, bool) {
	if a, ok := k.at[string(b)]; ok {
		return a, true
	}
	best := -1
	for i, g := range k.gaps {
		if n := g.to - g.from; n >= len(b) && (best < 0 || n < k.gaps[best].to-k.gaps[best].from) {
			best = i
		}
	}
	if best >= 0 {
		g := &k.gaps[best]
		s, from := g.seg, g.from
		k.fill = append(k.fill, func() { copy(s.Data[from:], b) })
		g.from += len(b)
		a := [2]int{s.Bank + from/bankSize, 0xA000 + from%bankSize}
		k.at[string(b)] = a
		k.bytes += len(b)
		k.inGaps += len(b)
		return a, true
	}
	for i := 0; ; i++ {
		if i == len(k.banks) {
			if i == k.max {
				return [2]int{}, false
			}
			k.banks = append(k.banks, make([]byte, 0, bankSize))
		}
		if len(k.banks[i])+len(b) <= bankSize {
			a := [2]int{k.first + i, 0xA000 + len(k.banks[i])}
			k.banks[i] = append(k.banks[i], b...)
			k.at[string(b)] = a
			k.bytes += len(b)
			return a, true
		}
	}
}

// Link bakes what fits, cheapest per byte first, and points the bytecode at
// it. When everything does not fit it tries again with fewer shapes.
func Link(parts []*Part, o Options) (*Result, error) {
	type shape struct {
		root
		ops   []op
		bytes int
		value float64
	}
	byRoot := map[root]*shape{}
	var order []*shape
	partOps := make([][]op, len(parts))
	partTargets := make([]map[int]bool, len(parts))
	var zoomed []root
	for i, p := range parts {
		partOps[i], partTargets[i] = scan(p)
		for _, q := range partOps[i] {
			if q.seg == nil {
				continue // drawn from a segment the part has not got
			}
			r := root{q.seg, q.off}
			if q.varZoom {
				zoomed = append(zoomed, r)
			}
			s := byRoot[r]
			if s == nil {
				s = &shape{root: r}
				byRoot[r] = s
				order = append(order, s)
			}
			s.ops = append(s.ops, q)
		}
	}
	res := &Result{}
	drawn := map[*Segment]int{}
	for _, s := range order {
		drawn[s.seg] += s.seg.Draws[s.off] + len(s.ops)
	}
	keep := order[:0:0]
	for _, s := range order {
		ok, seen, work := true, map[string]bool{}, 0
		for _, q := range s.ops {
			b, good := bakeOp(q)
			if !good || o.Exact && !q.fixed {
				ok = false
				break
			}
			if !seen[string(b)] {
				seen[string(b)] = true
				s.bytes += len(b)
			}
		}
		if !ok {
			continue
		}
		ls, _ := flatten(s.root, 64, false, 0, 0)
		for _, l := range ls {
			work += 2000 + 350*len(l.spans) // decoding cycles saved, about
		}
		// How often it was drawn in the trial runs, as a share of its
		// segment's draws: a part they hardly played counts like the others.
		// Every op counts as one more draw, for shapes they never came to.
		times := float64(s.seg.Draws[s.off]+len(s.ops)) / float64(drawn[s.seg])
		s.value = float64(work) * times / float64(s.bytes+linkSize)
		keep = append(keep, s)
	}
	total := len(order)
	sort.SliceStable(keep, func(i, j int) bool { return keep[i].value > keep[j].value })

	for ; ; keep = keep[:len(keep)*97/100] {
		if len(keep) == 0 || o.MaxBanks < 0 { // (without a spare bank there is still the polygons' own room)
			res.Skipped = total
			return res, nil
		}
		isBaked := map[root]bool{}
		for _, s := range keep {
			isBaked[s.root] = true
		}
		baked := func(q op) bool { return q.seg != nil && isBaked[root{q.seg, q.off}] }

		// polygon bytes still decoded
		used := map[*Segment][]bool{}
		mark := func(r root) {
			u := used[r.seg]
			w := &walker{seg: r.seg.Data, zoom: 64, scale: hiMul,
				touch: func(a, b int) {
					for ; a < b; a++ {
						u[a] = true
					}
				}}
			w.shape(r.off, 0, 0, -1, 0)
		}
		for _, p := range parts {
			for _, s := range []*Segment{p.Poly, p.Poly2} {
				if s != nil && used[s] == nil {
					used[s] = make([]bool, len(s.Data))
				}
			}
		}
		for _, r := range zoomed {
			mark(r)
		}
		for _, s := range order {
			if !isBaked[s.root] {
				mark(s.root)
			}
		}

		// Blocks may also go where polygons were; links take the gaps from
		// the start of a segment and blocks from its end.
		gapsDone := map[*Segment]bool{}
		pk := &packer{first: o.FirstBank, max: o.MaxBanks, at: map[string][2]int{}}
		reserve := map[*Segment]int{}
		for _, s := range keep {
			for _, q := range s.ops {
				reserve[s.seg] += linkSize + 4 // two more bytes, and odd addresses
				if q.seg != q.part.Poly {
					reserve[q.part.Poly] += linkSize + 4 // a merged run's
				}
			}
		}
		for _, p := range parts {
			for _, s := range []*Segment{p.Poly, p.Poly2} {
				if s != nil && !gapsDone[s] {
					gapsDone[s] = true
					pk.addGaps(s, used[s], reserve[s])
				}
			}
		}
		type linkKey struct {
			seg *Segment
			to  [2]int
			raw int // polygons to use at other zooms, -1: always baked, overlayLink
		}
		links, next, full := map[linkKey]int{}, map[*Segment]int{}, false
		link := func(s *Segment, data []byte, raw int) int {
			to, ok := pk.put(data)
			if !ok {
				full = true
				return 0
			}
			k := linkKey{s, to, raw}
			size := linkSize
			if raw >= 0 {
				size += 2
			}
			if at, ok := links[k]; ok {
				return at
			}
			u := used[s]
		find:
			for a := next[s]; a+size <= len(u); a += 2 {
				if a/bankSize != (a+size-1)/bankSize {
					continue
				}
				for i := range size {
					if u[a+i] {
						continue find
					}
				}
				next[s] = a // (a longer link may have skipped a gap)
				for i := range size {
					u[a+i] = true
				}
				links[k] = a
				return a
			}
			full = true
			return 0
		}
		type patch struct {
			part *Part
			pc   int
			b    []byte
		}
		var patches []patch
		*res = Result{Shapes: len(keep), Skipped: total - len(keep)}
		partRuns := make([][]run, len(parts))
		if o.Merge {
			for i, p := range parts {
				partRuns[i] = overlayRuns(p, partOps[i], partTargets[i], baked, o.Overlays)
			}
		}
		for i, p := range parts {
			merged := map[int]bool{}
			if o.Merge {
				for _, r := range partRuns[i] {
					raw := -1
					if r.over {
						raw = overlayLink
						res.Overlays++
					}
					at := link(p.Poly, r.data, raw) >> 1
					first, last := r.ops[0], r.ops[len(r.ops)-1]
					end := last.pc + last.n
					patches = append(patches, patch{p, first.pc, []byte{
						0x80 | byte(at>>8), byte(at), 0, 0, opJump, byte(end >> 8), byte(end)}})
					for _, q := range r.ops {
						merged[q.pc] = true
					}
					res.Runs++
					res.Merged += len(r.ops)
				}
			}
			for _, q := range partOps[i] {
				if merged[q.pc] || !baked(q) {
					continue
				}
				data, _ := bakeOp(q)
				raw := -1
				if q.varZoom {
					raw = q.off
				}
				at := link(q.seg, data, raw) >> 1
				if p.Code[q.pc]&0x80 != 0 {
					patches = append(patches, patch{p, q.pc, []byte{0x80 | byte(at>>8), byte(at)}})
				} else {
					patches = append(patches, patch{p, q.pc + 1, []byte{byte(at >> 8), byte(at)}})
				}
				res.Draws++
			}
		}
		if full {
			continue
		}
		for _, x := range patches {
			copy(x.part.Code[x.pc:], x.b)
		}
		for _, f := range pk.fill {
			f()
		}
		for k, at := range links {
			b := []byte{0x01, 0x80 | byte(k.to[0]), byte(k.to[1]), byte(k.to[1] >> 8)}
			if k.raw == overlayLink {
				b[0] = 0x05
			}
			if k.raw >= 0 {
				b[0] = 0x03
				b = append(b, byte(k.raw), byte(k.raw>>8))
			}
			copy(k.seg.Data[at:], b)
		}
		for _, b := range pk.banks {
			for len(b) < bankSize {
				b = append(b, 0xFF)
			}
			res.Banks = append(res.Banks, b)
		}
		res.Bytes, res.Links, res.Blocks, res.InGaps = pk.bytes, len(links), len(pk.at), pk.inGaps
		return res, nil
	}
}

func (r *Result) String() string {
	return fmt.Sprintf("%d of %d shapes baked: %d draws, %d more merged into %d (%d overlays); %d B (%d in place of polygons) in %d banks, %d links",
		r.Shapes, r.Shapes+r.Skipped, r.Draws, r.Merged, r.Runs, r.Overlays, r.Bytes, r.InGaps, len(r.Banks), r.Links)
}
