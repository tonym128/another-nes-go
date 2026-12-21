package awvm

import (
	"os"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

// Water is the part DEMO3.JOY plays.
const Water = 16002

// DemoJoy: the DOS demo's recorded play of part 16002 (DEMO3.JOY): pairs of
// (input mask, frames - 1) after a first pair whose count is used as is.
// Mask bits: 1 right, 2 left, 4 down, 8 up (jump), $80 action.
type DemoJoy struct {
	Buf           []byte
	Mask, Counter int
	Pos           int
}

// NewDemoJoy wraps a DEMO3.JOY buffer.
func NewDemoJoy(buf []byte) *DemoJoy {
	return &DemoJoy{Buf: buf, Mask: int(buf[0]), Counter: int(buf[1]), Pos: 2}
}

// Update steps the recording one frame, returning the current mask.
func (d *DemoJoy) Update() int {
	if d.Pos >= len(d.Buf) {
		return 0
	}
	if d.Counter == 0 {
		d.Mask = int(d.Buf[d.Pos])
		d.Counter = int(d.Buf[d.Pos+1])
		d.Pos += 2
	} else {
		d.Counter--
	}
	return d.Mask
}

// Done: nothing left but zeros.
func (d *DemoJoy) Done() bool {
	for _, b := range d.Buf[d.Pos:] {
		if b != 0 {
			return false
		}
	}
	return true
}

// DemoInput: input variables for one recorded mask, the way the original
// engine feeds DEMO3.JOY (up/down stays 0; jump/down, left/right and the
// masks).
func demoInput(vars *[256]int32, mask int) {
	vars[varPosmask] = int32(mask & 15)
	vars[varActmask] = int32(mask)
	switch {
	case mask&1 != 0:
		vars[varLeftright] = 1
	case mask&2 != 0:
		vars[varLeftright] = -1
	default:
		vars[varLeftright] = 0
	}
	switch {
	case mask&4 != 0:
		vars[varJumpdown] = 1
	case mask&8 != 0:
		vars[varJumpdown] = -1
	default:
		vars[varJumpdown] = 0
	}
	vars[varUpdown] = 0
	vars[varAction] = int32(mask >> 7)
}

// DemoResult is what play_demo3 returned: (VM frames, seconds, part reached
// or none).
type DemoResult struct {
	Frames  int
	Clock   float64
	Part    int
	Reached bool
}

// PlayDemo3 plays part 16002 with the demo's own recorded input, from the
// reset the original engine does for it (all variables 0), until the part
// changes or `seconds` pass. nil when the data has no DEMO3.JOY. Port of
// tools/awvm.py play_demo3.
func PlayDemo3(data *awbase.Data, parts map[int]awbase.PartRes, prof *Profile,
	onFrame func(*VM, []byte, int), seconds float64, strings map[int]string) (*DemoResult, error) {
	path, ok := awbase.FindFile(data.Dir, "demo3.joy")
	if !ok {
		return nil, nil
	}
	if _, ok := parts[Water]; !ok {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	joy := NewDemoJoy(raw)
	vm := New(data, parts, nil, prof, onFrame, strings)
	vm.Vars = [256]int32{}
	if err := vm.LoadPart(Water); err != nil {
		return nil, err
	}
	frames := 0
	for vm.Clock < seconds && frames < 200000 {
		demoInput(&vm.Vars, joy.Update())
		ok, err := vm.Frame()
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		frames++
		if vm.Part != Water {
			break
		}
	}
	res := &DemoResult{Frames: frames, Clock: vm.Clock}
	if vm.Part != Water {
		res.Part, res.Reached = vm.Part, true
	}
	return res, nil
}
