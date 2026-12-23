package awvm

import (
	"fmt"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

const (
	subMax = 16 // src/defs.inc: one line this long is a sprite subtitle

	w  = awbase.ScrW
	h  = awbase.ScrH
	tw = awbase.ScrW / 8
	th = awbase.ScrH / 8

	varCounter   = 0xF7
	varScrollY   = 0xF9
	varPause     = 0xFF
	varMusicMark = 0xF4
	varUpdown    = 0xE5
	varAction    = 0xFA
	varJumpdown  = 0xFB
	varLeftright = 0xFC
	varPosmask   = 0xFD
	varActmask   = 0xFE
	fps          = 60.0988
	pending      = 0xFF
)

// VM is a plain run of the Another World VM for the converter's colour
// planning: it follows the runtime's decoding of every opcode, but shapes
// are filled more simply, so pixels can differ from the ROM's at shape
// edges; that is fine for counting colours. Port of tools/awvm.py VM.
type VM struct {
	Strings map[int]string
	Data    *awbase.Data
	Parts   map[int]awbase.PartRes
	Prof    *Profile
	OnFrame func(*VM, []byte, int)

	Vars  [256]int32
	Pages [4][]byte
	Tags  [4][]byte
	// front/back are the two page pairs' pages; work is the page shapes and
	// text draw into. Pages 1-3 keep their shapes PENDING until shown or
	// copied (or page 0 changes), then take the palette asked for last.
	Front, Back, Work int
	Psub              [4]bool
	PalReq            int // -1: none
	Want              int
	CurPal            int
	Music             Music
	Clock             float64
	Part              int // -1: none
	ReqPart           int // -1: none

	Code, Poly, Poly2 []byte
	PC                [64]int
	ReqPC             [64]int
	State             [64]int
	ReqState          [64]int
	ip                int
	opPC              int      // address of the instruction running
	ov                *ovTrack // nil: not looking for overlays
}

// IVar is one parsed initial variable (config key and value), kept in the
// config's JSON order: a repeated low byte lands last.
type IVar struct{ K, V int }

// New builds a VM for a data dir and part table. initialVars is applied in
// order (the config's JSON order; a repeated low byte lands last).
func New(data *awbase.Data, parts map[int]awbase.PartRes, initialVars []IVar,
	prof *Profile, onFrame func(*VM, []byte, int), strings map[int]string) *VM {
	vm := &VM{
		Strings: strings, Data: data, Parts: parts, Prof: prof, OnFrame: onFrame,
		Front: 2, Back: 1, Work: 2, PalReq: -1, Part: -1, ReqPart: -1,
	}
	if strings == nil {
		vm.Strings = map[int]string{}
	}
	vm.Vars[0x3C] = 0x5A3C
	for _, kv := range initialVars {
		vm.Vars[kv.K&0xFF] = int32(awbase.S16(kv.V))
	}
	for p := 0; p < 4; p++ {
		vm.Pages[p] = make([]byte, w*h)
		vm.Tags[p] = make([]byte, w*h)
	}
	for i := range vm.PC {
		vm.PC[i] = 0xFFFF
		vm.ReqPC[i] = -1
	}
	return vm
}

// LoadPart makes pid the running part: its bytecode and polygon data, all
// threads reset.
func (vm *VM) LoadPart(pid int) error {
	pr, ok := vm.Parts[pid]
	if !ok {
		return fmt.Errorf("part %d is not in the part table", pid)
	}
	vm.Part = pid
	code, err := vm.Data.Load(pr.Code)
	if err != nil {
		return err
	}
	poly, err := vm.Data.Load(pr.Poly)
	if err != nil {
		return err
	}
	vm.Code, vm.Poly = code, poly
	if pr.Poly2 != 0 {
		p2, err := vm.Data.Load(pr.Poly2)
		if err != nil {
			return err
		}
		vm.Poly2 = p2
	} else {
		vm.Poly2 = nil
	}
	for i := range vm.PC {
		vm.PC[i] = 0xFFFF
		vm.ReqPC[i] = -1
		vm.State[i] = 0
		vm.ReqState[i] = 0
	}
	vm.PC[0] = 0
	seen := false
	for _, p := range vm.Prof.PartsSeen {
		if p == pid {
			seen = true
			break
		}
	}
	if !seen {
		vm.Prof.PartsSeen = append(vm.Prof.PartsSeen, pid)
	}
	return nil
}

// Frame runs one VM frame. false means the requested part is unknown (the
// run stops, as in the Python).
func (vm *VM) Frame() (bool, error) {
	if vm.ReqPart != -1 {
		pid := vm.ReqPart
		vm.ReqPart = -1
		if _, ok := vm.Parts[pid]; !ok {
			return false, nil
		}
		if err := vm.LoadPart(pid); err != nil {
			return false, err
		}
	}
	for t := 0; t < 64; t++ {
		vm.State[t] = vm.ReqState[t]
		if vm.ReqPC[t] != -1 {
			if vm.ReqPC[t] == 0xFFFE {
				vm.PC[t] = 0xFFFF
			} else {
				vm.PC[t] = vm.ReqPC[t]
			}
			vm.ReqPC[t] = -1
		}
	}
	for t := 0; t < 64; t++ {
		if vm.State[t] == 0 && vm.PC[t] != 0xFFFF {
			if err := vm.runThread(t); err != nil {
				return false, err
			}
			if vm.ReqPart != -1 {
				break
			}
		}
	}
	return true, nil
}

func (vm *VM) runThread(t int) error {
	vm.ip = vm.PC[t]
	stack := []int{}
	code := vm.Code
	for i := 0; i < 200000; i++ {
		if vm.ip >= len(code) {
			vm.PC[t] = 0xFFFF
			return nil
		}
		op := code[vm.ip]
		vm.opPC = vm.ip
		vm.ip++
		if op&0x80 != 0 {
			vm.opCine(op)
			continue
		}
		if op&0x40 != 0 {
			vm.opSprite(op)
			continue
		}
		r, err := vm.step(op, &stack)
		if err != nil {
			return err
		}
		if r == 1 { // yield
			vm.PC[t] = vm.ip
			return nil
		}
		if r == 2 { // kill
			vm.PC[t] = 0xFFFF
			return nil
		}
	}
	vm.PC[t] = 0xFFFF // runaway thread
	return nil
}

func (vm *VM) b() int {
	v := int(vm.Code[vm.ip])
	vm.ip++
	return v
}

func (vm *VM) w() int {
	v := (int(vm.Code[vm.ip]) << 8) | int(vm.Code[vm.ip+1])
	vm.ip += 2
	return v
}

func (vm *VM) step(op byte, stack *[]int) (int, error) {
	V := &vm.Vars
	s16 := func(v int) int32 { return int32(awbase.S16(v)) }
	switch op {
	case 0x00:
		v := vm.b()
		V[v] = s16(vm.w())
	case 0x01:
		d, s := vm.b(), vm.b()
		V[d] = V[s]
	case 0x02:
		d, s := vm.b(), vm.b()
		V[d] = s16(int(V[d]) + int(V[s]))
	case 0x03:
		v := vm.b()
		V[v] = s16(int(V[v]) + vm.w())
	case 0x04:
		a := vm.w()
		if len(*stack) >= 64 {
			return 2, nil
		}
		*stack = append(*stack, vm.ip)
		vm.ip = a
	case 0x05:
		if len(*stack) == 0 {
			return 2, nil
		}
		vm.ip = (*stack)[len(*stack)-1]
		*stack = (*stack)[:len(*stack)-1]
	case 0x06:
		return 1, nil
	case 0x07:
		vm.ip = vm.w()
	case 0x08:
		t := vm.b() & 63
		vm.ReqPC[t] = vm.w()
	case 0x09:
		v := vm.b()
		V[v] = s16(int(V[v]) - 1)
		a := vm.w()
		if V[v] != 0 {
			vm.ip = a
		}
	case 0x0A:
		cond := vm.b()
		bv := int(V[vm.b()])
		var av int
		if cond&0x80 != 0 {
			av = int(V[vm.b()])
		} else if cond&0x40 != 0 {
			av = s16int(vm.w())
		} else {
			av = vm.b()
		}
		a := vm.w()
		res := 4
		if bv == av {
			res = 1
		} else if bv < av {
			res = 2
		}
		table := [8]int{1, 6, 4, 5, 2, 3, 0, 0}
		if res&table[cond&7] != 0 {
			vm.ip = a
		}
	case 0x0B:
		vm.PalReq = vm.w() >> 8
		vm.Want = vm.PalReq & 31
	case 0x0C:
		s, e, typ := vm.b(), vm.b()&63, vm.b()
		if e >= s {
			for t := s; t <= e; t++ {
				if typ == 2 {
					vm.ReqPC[t] = 0xFFFE
				} else if typ < 2 {
					vm.ReqState[t] = typ
				}
			}
		}
	case 0x0D:
		vm.Work = vm.resolve(vm.b())
	case 0x0E:
		p := vm.resolve(vm.b())
		c := vm.b() & 15
		if p == 0 {
			vm.settleAll()
		}
		fillByte(vm.Pages[p], byte(c))
		tv := pending
		if p == 0 {
			tv = vm.Want
		}
		fillByte(vm.Tags[p], byte(tv))
		vm.Psub[p] = false
		if vm.ov != nil {
			vm.ov.fill(p, vm.opPC)
		}
	case 0x0F:
		vm.opCopy(vm.b(), vm.b())
	case 0x10:
		vm.opDisplay(vm.b())
	case 0x11:
		return 2, nil
	case 0x12:
		sid := vm.w()
		x, y, c := vm.b(), vm.b(), vm.b()
		vm.drawText(sid, x, y, c)
	case 0x13:
		d, s := vm.b(), vm.b()
		V[d] = s16(int(V[d]) - int(V[s]))
	case 0x14:
		v := vm.b()
		V[v] = s16(int(V[v]) & vm.w())
	case 0x15:
		v := vm.b()
		V[v] = s16(int(V[v]) | vm.w())
	case 0x16:
		v := vm.b()
		V[v] = s16(int(V[v]) << uint(vm.w()&15))
	case 0x17:
		v := vm.b()
		V[v] = s16((int(V[v]) & 0xFFFF) >> uint(vm.w()&15))
	case 0x18:
		vm.ip += 5 // sound effect: skipped here
	case 0x19:
		r := vm.w()
		if r > 16000 {
			vm.ReqPart = r
			return 2, nil
		}
		if 0 < r && r < 256 && r < len(vm.Data.Entries) &&
			vm.Data.Entries[r].Type == awbase.RTBitmap {
			bd, err := vm.Data.Load(r)
			if err != nil {
				return 0, err
			}
			if len(bd) > 0 {
				vm.settleAll()
				vm.Pages[0] = DecodeBitmap(bd)
				vm.Psub[0] = false
				fillByte(vm.Tags[0], byte(vm.Want))
				vm.Prof.Bitmaps.SetDefault(BMKey{vm.Part, r}, vm.Want)
			}
		}
	case 0x1A:
		res, delay, pos := vm.w(), vm.w(), vm.b()
		if res != 0 {
			mod, err := vm.Data.Load(res)
			if err != nil {
				vm.Music.Mod = nil
			} else {
				vm.Music.Start(mod, delay, pos)
			}
		} else if delay != 0 {
			vm.Music.Tempo(delay)
		} else {
			vm.Music.Mod = nil
		}
	default:
		return 2, nil
	}
	return 0, nil
}

// s16int is s16 without the int32 cast (op $0A compares against av).
func s16int(v int) int { return awbase.S16(v) }

func fillByte(b []byte, v byte) {
	for i := range b {
		b[i] = v
	}
}

func (vm *VM) resolve(p int) int {
	if p < 4 {
		return p
	}
	if p == 0xFE {
		return vm.Front
	}
	if p == 0xFF {
		return vm.Back
	}
	return 0
}

// settle: a page's PENDING pixels take the palette asked for last.
func (vm *VM) settle(p int) {
	t := vm.Tags[p]
	for i := range t {
		if t[i] == pending {
			t[i] = byte(vm.Want)
		}
	}
}

func (vm *VM) settleAll() {
	for p := 0; p < 4; p++ {
		vm.settle(p)
	}
}

func scaleY(y int) int { return (y * 123) >> 8 }

func (vm *VM) opCopy(src, dst int) {
	dst = vm.resolve(dst)
	if dst == 0 {
		vm.settleAll()
	}
	if src < 0xFE && src&0x80 != 0 {
		src &= 3
		if src == dst {
			return
		}
		sy := int(vm.Vars[varScrollY])
		if sy < -199 || sy > 199 {
			return
		}
		dy := scaleY(sy)
		if vm.ov != nil {
			vm.ov.copied(src, dst, vm.Part, dy)
		}
		vm.settle(src)
		vm.settle(dst)
		sp, st := vm.Pages[src], vm.Tags[src]
		dp, dt := vm.Pages[dst], vm.Tags[dst]
		for y := 0; y < h; y++ {
			ty := y + dy
			if 0 <= ty && ty < h {
				copy(dp[ty*w:(ty+1)*w], sp[y*w:(y+1)*w])
				copy(dt[ty*w:(ty+1)*w], st[y*w:(y+1)*w])
			}
		}
		return
	}
	if src >= 0xFE {
		src = vm.resolve(src)
	} else {
		src = vm.resolve(src & 0xBF)
	}
	if src != dst {
		if vm.ov != nil {
			vm.ov.copied(src, dst, vm.Part, 0)
		}
		vm.settle(src)
		copy(vm.Pages[dst], vm.Pages[src])
		copy(vm.Tags[dst], vm.Tags[src])
		vm.Psub[dst] = vm.Psub[src]
	}
}

func (vm *VM) opDisplay(p int) {
	if p == 0xFF {
		vm.Front, vm.Back = vm.Back, vm.Front
	} else if p != 0xFE {
		vm.Front = vm.resolve(p)
	}
	vm.Vars[varCounter] = 0
	pause := int(vm.Vars[varPause]) & 0xFF
	secs := 1 / fps
	if pause != 0 {
		secs = float64(min(80, pause)) * 0.02
	}
	if vm.PalReq != -1 {
		vm.CurPal = vm.PalReq & 31
		vm.PalReq = -1
	}
	vm.settle(vm.Front)
	vm.record(secs)
	if vm.ov != nil {
		vm.ov.shown(vm.Front)
	}
	vm.Clock += secs
	vm.Music.Advance(secs*fps, &vm.Vars)
}

func countBytes(page []byte, c byte) int {
	n := 0
	for _, v := range page {
		if v == c {
			n++
		}
	}
	return n
}

// record: what the front page shows under curPal — per-colour pixel seconds,
// tile colour sets, and the palettes that stay on screen together (links) or
// under one another (stale). Port of tools/awvm.py VM.record.
func (vm *VM) record(secs float64) {
	page, tag, pal := vm.Pages[vm.Front], vm.Tags[vm.Front], vm.CurPal
	st := vm.Prof.Stats(vm.Part, pal)
	st.Seconds += secs
	st.Frames++
	cur, _ := vm.Prof.Seconds.Get(vm.Part)
	vm.Prof.Seconds.Set(vm.Part, cur+secs)
	for c := 0; c < 16; c++ {
		if n := countBytes(page, byte(c)); n != 0 {
			st.Pix[c] += float64(n) * secs
		}
	}
	for ty := 0; ty < th; ty++ {
		for tx := 0; tx < tw; tx++ {
			var distinct [16]bool
			for j := 0; j < 8; j++ {
				base := (ty*8+j)*w + tx*8
				for k := 0; k < 8; k++ {
					distinct[page[base+k]] = true
				}
			}
			m := 0
			for c := 0; c < 16; c++ {
				if distinct[c] {
					m |= 1 << c
				}
			}
			old, _ := st.Tiles.Get(m)
			st.Tiles.Set(m, old+secs)
		}
	}
	// tags other than the shown palette: the picture stays under/over the
	// palette change (a fade shows one picture under several palettes)
	var tagSeen [256]bool
	onlyPal := true
	for _, v := range tag {
		if !tagSeen[int(v)] {
			tagSeen[int(v)] = true
			if int(v) != pal {
				onlyPal = false
			}
		}
	}
	if !onlyPal {
		var cnt [4096]int
		for i := range page {
			cnt[(int(tag[i])<<4)|int(page[i])]++
		}
		for t := 0; t < 256; t++ {
			if !tagSeen[t] || t == pal {
				continue
			}
			per := cnt[t*16 : t*16+16]
			sumPer := 0.0
			for _, v := range per {
				sumPer += float64(v)
			}
			lo, hi := t, pal
			if lo > hi {
				lo, hi = hi, lo
			}
			lk := LinkKey{vm.Part, lo, hi}
			old, _ := vm.Prof.Links.Get(lk)
			vm.Prof.Links.Set(lk, old+sumPer*secs)
			sk := StaleKey{vm.Part, t, pal}
			acc, found := vm.Prof.Stale.Get(sk)
			if !found {
				acc = make([]float64, 16)
				vm.Prof.Stale.Set(sk, acc)
			}
			for c := 0; c < 16; c++ {
				acc[c] += float64(per[c]) * secs
			}
		}
	}
	if vm.OnFrame != nil {
		vm.OnFrame(vm, page, pal)
	}
}

// DrawText draws text into the work page as the runtime does (3x4 glyphs
// every 4 pixels, lines 8 VM lines apart). A page's first text of one line
// and subMax characters or fewer is a sprite subtitle there and stays off
// the page. Port of tools/awvm.py VM.draw_text.
func (vm *VM) drawText(sid, x, y, color int) {
	text, ok := vm.Strings[sid]
	if !ok || text == "" {
		return
	}
	if !containsNL(text) && runeLen(text) <= subMax && !vm.Psub[vm.Work] {
		vm.Psub[vm.Work] = true // the page's one subtitle
		return
	}
	if vm.Work == 0 {
		vm.settleAll()
	}
	page, tag := vm.Pages[vm.Work], vm.Tags[vm.Work]
	t := pending
	if vm.Work != 0 {
		t = vm.Want
	}
	cx, ty := x*4, y
	for _, ch := range text {
		if ch == '\n' {
			cx, ty = x*4, ty+8
			continue
		}
		g := awbase.GlyphFor(ch)
		sy := scaleY(ty)
		for r := 0; r < 4; r++ {
			for k := 0; k < 3; k++ {
				if !g[r][k] {
					continue
				}
				px, py := cx+k, sy+r
				if 0 <= px && px < w && 0 <= py && py < h {
					page[py*w+px] = byte(color & 15)
					tag[py*w+px] = byte(t)
				}
			}
		}
		cx += 4
	}
}

func containsNL(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return true
		}
	}
	return false
}

func runeLen(s string) int {
	n := 0
	for range s {
		n++
	}
	return n
}

// ---------------------------------------------------------------- shapes

func (vm *VM) seg(which int) []byte {
	if which == 2 {
		return vm.Poly2
	}
	return vm.Poly
}

func (vm *VM) opCine(op byte) {
	b := vm.b()
	off := (((int(op) << 8) | b) << 1) & 0xFFFF
	x, y := vm.b(), vm.b()
	if y > 199 {
		x += y - 199
		y = 199
	}
	vm.Prof.Draws[DrawKey{vm.Parts[vm.Part].Poly, off}]++
	if vm.ov != nil {
		vm.ov.draw(vm.Work, vm.opPC, true)
	}
	vm.drawShape(vm.Poly, off, x, y, 64, 0xFF, 0)
}

func (vm *VM) opSprite(op byte) {
	off := (vm.w() << 1) & 0xFFFF
	x := vm.b()
	if op&0x20 == 0 {
		if op&0x10 == 0 {
			x = (x << 8) | vm.b()
			x = awbase.S16(x)
		} else {
			x = int(vm.Vars[x])
		}
	} else if op&0x10 != 0 {
		x += 0x100
	}
	y := vm.b()
	if op&0x08 == 0 {
		if op&0x04 == 0 {
			y = awbase.S16((y << 8) | vm.b())
		} else {
			y = int(vm.Vars[y])
		}
	}
	zoom, seg, res := 64, vm.Poly, vm.Parts[vm.Part].Poly
	if op&0x02 != 0 {
		if op&0x01 != 0 {
			seg, res = vm.Poly2, vm.Parts[vm.Part].Poly2
		} else {
			zoom = vm.b()
		}
	} else if op&0x01 != 0 {
		zoom = int(vm.Vars[vm.b()]) & 0xFFFF
	}
	vm.Prof.Draws[DrawKey{res, off}]++
	if vm.ov != nil {
		vm.ov.draw(vm.Work, vm.opPC, op&0x30 != 0x10 && op&0x0C != 0x04 && op&0x03 != 0x01)
	}
	vm.drawShape(seg, off, x, y, zoom, 0xFF, 0)
}

// DrawShape walks the polygon tree at off, filling at x, y with zoom.
// color 0xFF takes each sub-shape's own colour; -1 (the static profiler)
// does too, through the same 0x80 test. Port of tools/awvm.py draw_shape.
func (vm *VM) drawShape(seg []byte, off, x, y, zoom, color, depth int) {
	if off >= len(seg) || depth > 16 {
		return
	}
	p := off
	t := int(seg[p])
	p++
	mz := func(v int) int { return (v * zoom) >> 6 }
	if t >= 0xC0 {
		if color&0x80 != 0 {
			color = t & 0x3F
		}
		vm.fillPolygon(seg, p, x, y, zoom, color)
		return
	}
	if t&0x3F != 2 {
		return
	}
	x -= mz(int(seg[p]))
	y -= mz(int(seg[p+1]))
	n := int(seg[p+2])
	p += 3
	for i := 0; i <= n; i++ {
		if p+4 > len(seg) {
			return
		}
		o := (int(seg[p]) << 8) | int(seg[p+1])
		cx, cy := x+mz(int(seg[p+2])), y+mz(int(seg[p+3]))
		p += 4
		col := 0xFF
		if o&0x8000 != 0 {
			col = int(seg[p]) & 0x7F
			p += 2
		}
		vm.drawShape(seg, (o<<1)&0xFFFF, cx, cy, zoom, col, depth+1)
	}
}

// FillPolygon scan-fills the polygon at p into the work page. Port of
// tools/awvm.py fill_polygon.
func (vm *VM) fillPolygon(seg []byte, p, x, y, zoom, color int) {
	if p+3 > len(seg) {
		return
	}
	mz := func(v int) int { return (v * zoom) >> 6 }
	bbw, bbh := mz(int(seg[p])), mz(int(seg[p+1]))
	n := int(seg[p+2])
	p += 3
	x1, y1 := x-(bbw>>1), y-(bbh>>1)
	if x1 > 319 || x+(bbw>>1) < 0 || y1 > 199 || y+(bbh>>1) < 0 {
		return
	}
	if n&1 != 0 || n < 4 || p+2*n > len(seg) {
		return
	}
	n = min(n, 64)
	vs := make([][2]int, n)
	for i := 0; i < n; i++ {
		vs[i] = [2]int{(x1 + mz(int(seg[p]))) >> 1, scaleY(y1 + mz(int(seg[p+1])))}
		p += 2
	}
	if color == 0x10 {
		return // blend: left as it is in the counts
	}
	if vm.Work == 0 {
		vm.settleAll()
	}
	page, tag := vm.Pages[vm.Work], vm.Tags[vm.Work]
	var src, srct []byte
	if color == 0x11 {
		src, srct = vm.Pages[0], vm.Tags[0]
	}
	cb := byte(color & 15)
	tb := byte(pending)
	if vm.Work == 0 {
		tb = byte(vm.Want)
	}
	i, j := 1, n-2
	y = min(vs[0][1], vs[n-1][1])
	cnt := n
	for {
		cnt -= 2
		if cnt == 0 {
			break
		}
		hh := vs[i][1] - vs[i-1][1]
		if hh < 0 {
			break
		}
		lx0, lx1 := vs[j+1][0], vs[j][0]
		rx0, rx1 := vs[i-1][0], vs[i][0]
		for k := 0; k < max(hh, 1); k++ {
			yy := y + k
			if 0 <= yy && yy < h {
				f := 0.0
				if hh != 0 {
					f = float64(k) / float64(hh)
				}
				a := int(float64(lx0) + (float64(lx1)-float64(lx0))*f)
				b := int(float64(rx0) + (float64(rx1)-float64(rx0))*f)
				if a > b {
					a, b = b, a
				}
				a, b = max(a, 0), min(b, w-1)
				if a <= b {
					o := yy * w
					if src == nil {
						fillByte(page[o+a:o+b+1], cb)
						fillByte(tag[o+a:o+b+1], tb)
					} else {
						copy(page[o+a:o+b+1], src[o+a:o+b+1])
						copy(tag[o+a:o+b+1], srct[o+a:o+b+1])
					}
				}
			}
		}
		y += hh
		i++
		j--
	}
}
