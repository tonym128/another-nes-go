package awvm

import (
	"fmt"
	"os"
	"sort"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

// KeptPage is the page a game paints a backdrop on once and copies to the
// page it is drawing every frame.
const KeptPage = 3

// Overlays are draws the converter may paint into the backdrop as well, so
// that the runtime only has to draw them again where something moved: fixed
// draws a script makes on (nearly) every frame over the same backdrop (a foreground).
type Overlays struct {
	On map[int]map[int]bool  // part -> addresses of the draws
	In map[int]map[int][]int // part -> a backdrop's last draw -> the overlays over it, in order
}

type ovEpoch struct {
	part, last int         // last: address of the draw that finished the backdrop, -1: not a draw
	frames     int         // pictures shown over it
	count      map[int]int // draw address -> pictures it was in
	order      []int       // in the order first drawn
	shifted    bool        // copied scrolled: overlays would not move with it
}

// ovTrack watches the pages of a run.
type ovTrack struct {
	epochs []*ovEpoch
	cur    *ovEpoch             // the backdrop as it is now, once it has been copied
	last   int                  // address of the last op that changed the kept page, -1: not a fixed draw
	over   [4]*ovEpoch          // the backdrop each page was copied from, nil: something else
	drawn  [4][]int             // fixed draws on each page since
	loose  map[int]map[int]bool // draws onto anything but such a copy need not count
}

func newOvTrack() *ovTrack { return &ovTrack{last: -1} }

func (t *ovTrack) reset() { *t = ovTrack{epochs: t.epochs, last: -1} }

// changed: the op at pc wrote page p (draw: a fixed, plain draw of it).
func (t *ovTrack) changed(p, pc int, draw bool) {
	if p == KeptPage {
		t.cur = nil
		t.last = -1
		if draw {
			t.last = pc
		}
	}
}

func (t *ovTrack) fill(p, pc int) {
	t.changed(p, pc, false)
	t.over[p], t.drawn[p] = nil, nil
}

func (t *ovTrack) copied(src, dst, part, dy int) {
	t.changed(dst, 0, false)
	t.over[dst], t.drawn[dst] = nil, nil
	if src != KeptPage || dst == KeptPage {
		t.over[dst], t.drawn[dst] = t.over[src], append([]int(nil), t.drawn[src]...)
		return
	}
	if t.cur == nil {
		t.cur = &ovEpoch{part: part, last: t.last, count: map[int]int{}}
		t.epochs = append(t.epochs, t.cur)
	}
	if dy < -2 || dy > 2 {
		t.cur.shifted = true
	}
	t.over[dst] = t.cur
}

func (t *ovTrack) draw(p, pc int, fixed bool) {
	t.changed(p, pc, fixed)
	if fixed && p != KeptPage && t.over[p] != nil {
		t.drawn[p] = append(t.drawn[p], pc)
	}
}

func (t *ovTrack) shown(p int) {
	e := t.over[p]
	if e == nil {
		return
	}
	e.frames++
	seen := map[int]bool{}
	for _, pc := range t.drawn[p] {
		if !seen[pc] {
			seen[pc] = true
			if e.count[pc] == 0 {
				e.order = append(e.order, pc)
			}
			e.count[pc]++
		}
	}
}

// solve finds the draws that are in every picture over every backdrop they
// are ever drawn over, always after the same last draw of the backdrop.
func (t *ovTrack) solve() *Overlays {
	type at struct{ part, pc int }
	bad := map[at]bool{}
	for changed := true; changed; {
		changed = false
		drop := func(part, pc int) {
			if !bad[at{part, pc}] {
				bad[at{part, pc}] = true
				changed = true
			}
		}
		byLast := map[at][]*ovEpoch{}
		for _, e := range t.epochs {
			if e.frames == 0 {
				continue
			}
			for _, pc := range e.order {
				// (a few pictures may be without it: a fade to black at the end)
				if missed := e.frames - e.count[pc]; missed > 12 || missed*10 > e.frames || e.last < 0 || e.shifted {
					drop(e.part, pc)
				}
			}
			k := at{e.part, e.last}
			byLast[k] = append(byLast[k], e)
		}
		for k, es := range byLast {
			for _, a := range es {
				for _, pc := range a.order {
					for _, b := range es {
						if b.count[pc] == 0 {
							drop(k.part, pc)
						}
					}
				}
			}
		}
	}
	o := &Overlays{On: map[int]map[int]bool{}, In: map[int]map[int][]int{}}
	for _, e := range t.epochs {
		if e.frames == 0 || e.last < 0 {
			continue
		}
		var list []int
		for _, pc := range e.order {
			if !bad[at{e.part, pc}] {
				list = append(list, pc)
			}
		}
		if len(list) == 0 {
			continue
		}
		if o.On[e.part] == nil {
			o.On[e.part], o.In[e.part] = map[int]bool{}, map[int][]int{}
		}
		if _, ok := o.In[e.part][e.last]; !ok {
			o.In[e.part][e.last] = list
		}
		for _, pc := range list {
			o.On[e.part][pc] = true
		}
	}
	return o
}

// Recorded input: pairs of (part - 16000, keys) a VM frame. Keys: bits 0-3
// right, left, down, up; 4 action; 5 the part starts afresh here; 6 the
// player character is killed (see KillVars).
const (
	keyAction = 16
	keyStart  = 32
	keyKill   = 64
)

// PlayKeys plays recorded input files, for the profile and the overlays.
func PlayKeys(data *awbase.Data, cfg ProfileCfg, prof *Profile, paths []string,
	onFrame func(*VM, []byte, int), log func(string, ...any)) error {
	track := newOvTrack()
	for _, path := range paths {
		keys, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		track.reset()
		vm := New(data, cfg.Parts, cfg.InitialVars, prof, onFrame, cfg.Strings)
		vm.ov = track
		lost := 0
		for i := 0; i+1 < len(keys); i += 2 {
			pid, k := 16000+int(keys[i]), int(keys[i+1])
			if _, ok := cfg.Parts[pid]; !ok {
				return fmt.Errorf("%s: part %d is not in the data", path, pid)
			}
			if vm.Part == -1 || k&keyStart != 0 {
				if err := vm.LoadPart(pid); err != nil {
					return err
				}
			}
			mask := k & 15
			if k&keyAction != 0 {
				mask |= 0x80
			}
			walkerInput(&vm.Vars, mask)
			if k&keyKill != 0 {
				for _, v := range cfg.KillVars {
					vm.Vars[v.K&0xFF] = int32(v.V)
				}
			}
			if ok, err := vm.Frame(); err != nil {
				return err
			} else if !ok {
				break
			}
			if vm.Part != pid {
				lost++
			}
		}
		if log != nil {
			log("  recorded play %s: %d VM frames, %d out of step, %.0f s", path, len(keys)/2, lost, vm.Clock)
		}
		if lost > len(keys)/200 {
			return fmt.Errorf("%s does not fit this game any more: record it again", path)
		}
	}
	prof.Overlays = track.solve()
	if log != nil {
		var pids []int
		for pid := range prof.Overlays.On {
			pids = append(pids, pid)
		}
		sort.Ints(pids)
		for _, pid := range pids {
			log("  part %d: %d foreground draws painted into %d backdrops", pid, len(prof.Overlays.On[pid]), len(prof.Overlays.In[pid]))
		}
	}
	return nil
}
