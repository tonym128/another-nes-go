package bake

import "github.com/tonym128/another-nes-go/internal/awvm"

// A foreground a script draws over every picture is painted into the backdrop
// too, with the backdrop's last draw. The runtime then draws it again only in
// the cells (a tile row, 5 tiles wide: its dirty chunks) something else was
// drawn on this frame (src/ext.s, bk_overlay).

const cellW = 40

// encodeOverlay writes fixed layers cell by cell: 48 offsets from the start of
// the data (0: nothing in this cell), 4 a tile row, then each cell's segments
// as in encode, with screen coordinates, ended by $FF.
func encodeOverlay(layers []layer) ([]byte, bool) {
	out := make([]byte, 2*48)
	seen := map[string]int{}
	for row := range scrH / 8 {
		for col := range scrW / cellW {
			x0, x1 := col*cellW, col*cellW+cellW-1
			var covered [8][cellW]bool
			var cell []layer
			for i := len(layers) - 1; i >= 0; i-- {
				l := layers[i]
				if l.color == colBlend || l.color == colCopy {
					return nil, false
				}
				var keep []span
				for _, s := range l.spans {
					if s.y>>3 != row || s.xl > x1 || s.xr < x0 {
						continue
					}
					s.xl, s.xr = max(s.xl, x0), min(s.xr, x1)
					c := &covered[s.y&7]
					if s.y&3 != 2 { // (those lines choose the tiles' palettes)
						for s.xl <= s.xr && c[s.xl-x0] {
							s.xl++
						}
						for s.xl <= s.xr && c[s.xr-x0] {
							s.xr--
						}
						if s.xl > s.xr {
							continue
						}
					}
					keep = append(keep, s)
				}
				for _, s := range keep {
					for x := s.xl; x <= s.xr; x++ {
						covered[s.y&7][x-x0] = true
					}
				}
				if len(keep) > 0 {
					cell = append(cell, layer{l.color, keep})
				}
			}
			if len(cell) == 0 {
				continue
			}
			for a, b := 0, len(cell)-1; a < b; a, b = a+1, b-1 {
				cell[a], cell[b] = cell[b], cell[a]
			}
			seg := segments(cell, 0, 0)
			at, ok := seen[string(seg)]
			if !ok {
				at = len(out)
				seen[string(seg)] = at
				out = append(out, seg...)
			}
			i := 2 * (row*4 + col)
			out[i], out[i+1] = byte(at), byte(at>>8)
		}
	}
	return out, true
}

// overlayRuns is runs with the overlays taken into account. One that cannot be
// encoded, or that is not baked, takes all of its part's down with it: every
// backdrop has to hold exactly the overlays drawn over it.
func overlayRuns(p *Part, ops []op, targets map[int]bool, baked func(op) bool, o *awvm.Overlays) []run {
	none := func(op) bool { return false }
	noExtra := func(op) []op { return nil }
	plain := func() []run { r, _ := runs(ops, targets, baked, none, noExtra); return r }
	if o == nil || len(o.On[p.PID]) == 0 {
		return plain()
	}
	at := map[int]op{}
	for _, q := range ops {
		at[q.pc] = q
	}
	bad := map[int]bool{}
	usable := func(pc int) bool {
		q, ok := at[pc]
		if !ok || bad[pc] || !q.fixed || q.varZoom || !baked(q) {
			return false
		}
		ls, _ := flatten(root{q.seg, q.off}, q.zoom, true, q.x, q.y)
		for _, l := range ls {
			if l.color == colBlend || l.color == colCopy {
				return false
			}
		}
		return true
	}
	for {
		for last, list := range o.In[p.PID] {
			if !usable(last) {
				for _, pc := range list {
					bad[pc] = true
				}
			}
		}
		over := func(q op) bool { return o.On[p.PID][q.pc] && usable(q.pc) }
		extra := func(q op) (out []op) {
			for _, pc := range o.In[p.PID][q.pc] {
				if usable(pc) {
					out = append(out, at[pc])
				}
			}
			return out
		}
		r, failed := runs(ops, targets, baked, over, extra)
		if len(failed) == 0 {
			return r
		}
		for _, q := range failed {
			if over(q) {
				bad[q.pc] = true
			}
			for _, e := range extra(q) {
				bad[e.pc] = true
			}
		}
	}
}
