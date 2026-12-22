// Package bake turns Another World polygon shapes into scanline segments at
// conversion time, so the NES runtime only has to write bytes (src/ext.s).
// The arithmetic is the 6502 rasteriser's own (src/core.s: fill_polygon,
// quad_strip, edge_step), so a baked shape is pixel-identical to a decoded
// one at the position phase it was baked for.
package bake

const (
	scrW = 160
	scrH = 96

	colBlend = 0x10
	colCopy  = 0x11

	maxDepth = 16
)

// span is one scanline of one polygon, ordered (xl <= xr).
type span struct{ y, xl, xr int }

// layer is one polygon's scanlines.
type layer struct {
	color int
	spans []span
}

func hiMul(v int) int { return (v * 123) >> 8 }

// scaleY is the runtime's scale_y: 0-255 by table, the rest as sign and
// magnitude (so negative values round towards zero).
func scaleY(y int) int {
	if y < 0 {
		return -hiMul(-y)
	}
	return hiMul(y)
}

var rcp = func() [256]int {
	var r [256]int
	for h := 2; h < 256; h++ {
		// round half to even, as awbase.PyRound does for the runtime's table
		q, m := 65536/h, 65536%h
		if 2*m > h || (2*m == h && q&1 != 0) {
			q++
		}
		r[h] = min(q, 0xFFFF)
	}
	return r
}()

// edgeStep is dx over h rows as 16.8 fixed point.
func edgeStep(dx, h int) int {
	if dx == 0 {
		return 0
	}
	neg := dx < 0
	if neg {
		dx = -dx
	}
	for h > 255 {
		h >>= 1
		dx >>= 1
	}
	var s int
	if h == 1 {
		s = dx << 8
	} else {
		s = (dx * rcp[h]) >> 8
	}
	if neg {
		return -s
	}
	return s
}

// walker flattens a shape tree at one position.
type walker struct {
	seg    []byte
	zoom   int // 64: 1:1
	scale  func(int) int
	clip   bool // keep only what is on screen (fixed-position shapes)
	layers []layer
	bad    bool
	touch  func(from, to int) // every byte range read
}

// mz scales a polygon data byte (the runtime's mulzoom).
func (w *walker) mz(v byte) int { return int(v) * w.zoom >> 6 }

func (w *walker) read(p, n int) bool {
	if p+n > len(w.seg) {
		w.bad = true
		return false
	}
	if w.touch != nil {
		w.touch(p, p+n)
	}
	return true
}

func (w *walker) shape(off, x, y, color, depth int) {
	if depth > maxDepth {
		w.bad = true
		return
	}
	if !w.read(off, 1) {
		return
	}
	t := int(w.seg[off])
	p := off + 1
	if t >= 0xC0 {
		if color < 0 {
			color = t & 0x3F
		}
		w.polygon(p, x, y, color)
		return
	}
	if t&0x3F != 2 {
		return
	}
	if !w.read(p, 3) {
		return
	}
	x -= w.mz(w.seg[p])
	y -= w.mz(w.seg[p+1])
	n := int(w.seg[p+2])
	p += 3
	for i := 0; i <= n; i++ {
		if !w.read(p, 4) {
			return
		}
		o := int(w.seg[p])<<8 | int(w.seg[p+1])
		cx, cy := x+w.mz(w.seg[p+2]), y+w.mz(w.seg[p+3])
		p += 4
		col := -1
		if o&0x8000 != 0 {
			if !w.read(p, 2) {
				return
			}
			col = int(w.seg[p]) & 0x7F
			p += 2
		}
		w.shape(o<<1&0xFFFF, cx, cy, col, depth+1)
	}
}

func (w *walker) polygon(p, x, y, color int) {
	if !w.read(p, 3) {
		return
	}
	bw, bh, n := w.mz(w.seg[p]), w.mz(w.seg[p+1]), int(w.seg[p+2])
	p += 3
	x1, y1 := x-bw>>1, y-bh>>1
	if n&1 != 0 {
		return
	}
	if n > 64 {
		w.bad = true // the runtime draws the first 64 points only
		return
	}
	if !w.read(p, 2*n) {
		return
	}
	if w.clip && (x1 > 319 || x+bw>>1 < 0 || y1 > 199 || y+bh>>1 < 0) {
		return
	}
	switch {
	case color == colBlend || color == colCopy:
	default:
		color &= 15
	}
	l := layer{color: color}
	add := func(yy, a, b int) {
		if a > b {
			a, b = b, a
		}
		if w.clip {
			if yy < 0 || yy >= scrH || b < 0 || a >= scrW {
				return
			}
			a, b = max(a, 0), min(b, scrW-1)
		}
		l.spans = append(l.spans, span{yy, a, b})
	}
	if n == 4 && bw == 0 && bh <= 1 {
		add(w.scale(y), x>>1, x>>1)
	} else if n >= 4 {
		vx, vy := make([]int, n), make([]int, n)
		for i := range n {
			vx[i] = (x1 + w.mz(w.seg[p+2*i])) >> 1
			vy[i] = w.scale(y1 + w.mz(w.seg[p+2*i+1]))
		}
		yy := min(vy[0], vy[n-1])
		for i, j := 0, n-1; i < n/2-1; i, j = i+1, j-1 {
			h := vy[i+1] - vy[i]
			if h <= 0 {
				continue
			}
			xr, xl := vx[i]<<8+0x80, vx[j]<<8+0x80
			sr, sl := edgeStep(vx[i+1]-vx[i], h), edgeStep(vx[j-1]-vx[j], h)
			for range h {
				add(yy, xl>>8, xr>>8)
				xl += sl
				xr += sr
				yy++
			}
			if w.clip && yy >= scrH {
				break
			}
		}
	}
	if len(l.spans) > 0 {
		w.layers = append(w.layers, l)
	}
}

// cull drops scanlines that later layers cover completely. Lines 2 and 6 of
// a tile row also choose the tiles' palettes, and each choice depends on the
// one before, so those lines always stay: the result is the same page, tile
// palettes included. y0 is the screen line spans' y values count from (only
// known, and culling only done, for fixed-position shapes).
func cull(layers []layer) []layer {
	var covered [scrH][scrW]bool
	out := make([]layer, 0, len(layers))
	for i := len(layers) - 1; i >= 0; i-- {
		l := layers[i]
		var keep []span
		for _, s := range l.spans {
			vis := s.y&3 == 2
			for x := s.xl; x <= s.xr && !vis; x++ {
				vis = !covered[s.y][x]
			}
			if vis {
				keep = append(keep, s)
			}
		}
		// Blending keeps what is under it; copying from page 0 draws nothing
		// when the page drawn on is page 0 itself. Neither covers anything.
		if l.color != colBlend && l.color != colCopy {
			for _, s := range l.spans {
				for x := s.xl; x <= s.xr; x++ {
					covered[s.y][x] = true
				}
			}
		}
		if len(keep) > 0 {
			out = append(out, layer{l.color, keep})
		}
	}
	for a, b := 0, len(out)-1; a < b; a, b = a+1, b-1 {
		out[a], out[b] = out[b], out[a]
	}
	return out
}

const rectMin = 3 // equal lines in a row worth a rectangle segment

// encode writes layers in ext.s's format. The coordinates count from the
// shape's origin, already scaled. ok is false when the shape does not fit
// the format (over 256 pixels wide, or too far from its origin).
func encode(layers []layer) (out []byte, ok bool) {
	x0, x1, y0, y1 := 1<<20, -1<<20, 1<<20, -1<<20
	for _, l := range layers {
		for _, s := range l.spans {
			x0, x1 = min(x0, s.xl), max(x1, s.xr)
			y0, y1 = min(y0, s.y), max(y1, s.y)
		}
	}
	if x0 > x1 { // nothing to draw: a one-pixel box far off screen
		return []byte{0x00, 0x40, 0, 0, 0, 0xFF}, true
	}
	if x1-x0 > 255 || y1-y0 > 127 || y0 < -128 || y0 > 127 {
		return nil, false
	}
	out = []byte{byte(x0), byte(x0 >> 8), byte(y0), byte(x1 - x0), byte(y1 - y0)}
	for _, l := range layers {
		sp := l.spans
		for i := 0; i < len(sp); {
			// lines that follow one another
			j := i + 1
			for j < len(sp) && sp[j].y == sp[j-1].y+1 {
				j++
			}
			lines := func(a, b int) {
				for a < b {
					n := min(b-a, scrH)
					out = append(out, byte(l.color), byte(sp[a].y-y0), byte(n))
					for _, s := range sp[a : a+n] {
						out = append(out, byte(s.xl-x0), byte(s.xr-x0))
					}
					a += n
				}
			}
			from := i
			for k := i; k < j; {
				m := k + 1
				for m < j && m-k < scrH && sp[m].xl == sp[k].xl && sp[m].xr == sp[k].xr {
					m++
				}
				if m-k >= rectMin || (m-k > 1 && m-k == j-i) {
					lines(from, k)
					out = append(out, byte(l.color)|0x80, byte(sp[k].y-y0), byte(m-k),
						byte(sp[k].xl-x0), byte(sp[k].xr-x0))
					from = m
				}
				k = m
			}
			lines(from, j)
			i = j
		}
	}
	return append(out, 0xFF), true
}
