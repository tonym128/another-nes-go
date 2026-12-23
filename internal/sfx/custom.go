package sfx

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

// A game's own patches, for its own sounds (the config's sound_patches file,
// see docs/config.md). JSON: sound resource -> patch.

// Patch is one sound for the engine's effect sequencer (src/util.s).
type Patch struct {
	Mode   byte // the DIR_SFX mode byte
	Script []byte
}

const (
	modeSequence = 0x80
	modeLayered  = 0xC0
	keep         = 1 << 20 // a null argument
)

type arg struct {
	name     string
	min, max int
}

var (
	note  = arg{"note", -128, 127}
	dur   = arg{"frames", 1, 255}
	slide = arg{"slide", -128, 127}
	vol   = arg{"volume", 0, 15}
	fade  = arg{"fade", -128, 127}
	short = arg{"short", 0, 1}
	per   = arg{"period", 0, 15}
)

// The commands and their arguments, in order.
var commands = map[string][]arg{
	"wait":           {{"frames", 1, 127}},
	"triangle":       {note, dur, slide},
	"noise":          {per, dur, vol, fade, slide, short, {"follow", 0, 1}},
	"pulse":          {note, dur, vol, fade, slide, {"duty", 0, 3}, {"vibrato", 0, 3}},
	"noise_slide":    {slide, fade, per, short},
	"triangle_slide": {slide},
	"pulse_slide":    {slide, fade},
	"noise_volume":   {vol, fade},
	"pulse_volume":   {vol, fade},
}

// needed: how many of a command's arguments cannot be left out (they are 0,
// or kept as they were for noise_slide).
var needed = map[string]int{"noise": 4, "pulse": 4, "noise_slide": 2}

// ParsePatches reads the JSON of a patch file.
func ParsePatches(raw []byte) (map[int]Patch, error) {
	var file map[string]struct {
		Note    *int                `json:"note"`    // the VM note the script's notes are written for
		Layered bool                `json:"layered"` // starts all its voices at once, over what is playing
		Script  [][]json.RawMessage `json:"script"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return nil, err
	}
	out := map[int]Patch{}
	for k, p := range file {
		res, err := awbase.ParseNum(k)
		if err != nil {
			return nil, fmt.Errorf("sound %q: %w", k, err)
		}
		at := 0
		if p.Note != nil {
			at = *p.Note
		}
		b := Patch{Mode: modeSequence}
		if p.Layered {
			b.Mode = modeLayered
		}
		if len(p.Script) == 0 {
			return nil, fmt.Errorf("sound %s: no script", k)
		}
		for i, c := range p.Script {
			code, err := compile(c, at, p.Layered)
			if err != nil {
				return nil, fmt.Errorf("sound %s, command %d: %w", k, i+1, err)
			}
			b.Script = append(b.Script, code...)
		}
		b.Script = append(b.Script, 0)
		if _, twice := out[res]; twice {
			return nil, fmt.Errorf("sound %s is there twice", k)
		}
		out[res] = b
	}
	return out, nil
}

func compile(c []json.RawMessage, at int, layered bool) ([]byte, error) {
	if len(c) == 0 {
		return nil, fmt.Errorf("it is empty")
	}
	var name string
	if err := json.Unmarshal(c[0], &name); err != nil {
		return nil, fmt.Errorf("it does not start with a name")
	}
	args, ok := commands[name]
	if !ok {
		return nil, fmt.Errorf("there is no %q", name)
	}
	if name == "wait" && layered {
		return nil, fmt.Errorf("a layered patch cannot wait")
	}
	least, ok := needed[name]
	if !ok {
		least = len(args)
	}
	if n := len(c) - 1; n < least || n > len(args) {
		return nil, fmt.Errorf("%s takes %d to %d numbers, not %d", name, least, len(args), n)
	}
	v := make([]int, len(args))
	for i, a := range args {
		optional := name == "noise_slide" && i >= least
		if optional {
			v[i] = keep
		}
		if i+1 >= len(c) || (optional && string(c[i+1]) == "null") {
			continue
		}
		v[i] = keep
		if err := json.Unmarshal(c[i+1], &v[i]); err != nil || v[i] < a.min || v[i] > a.max {
			return nil, fmt.Errorf("%s: %s is %s, not %d to %d", name, a.name, c[i+1], a.min, a.max)
		}
	}
	pitch := func(n int) (byte, error) {
		if n = n - at + 32; n < 0 || n > 255 {
			return 0, fmt.Errorf("%s: the note is out of reach", name)
		}
		return byte(n), nil
	}
	switch name {
	case "wait":
		return []byte{byte(v[0])}, nil
	case "triangle":
		n, err := pitch(v[0])
		return []byte{0x80, n, byte(v[1]), byte(v[2])}, err
	case "noise":
		return []byte{0x81, byte(v[0] << 4), byte(v[4]), byte(v[5]<<7 | v[6]), byte(v[1]), byte(v[2]), byte(v[3])}, nil
	case "pulse":
		n, err := pitch(v[0])
		// $30: constant volume, $01: the fade is signed
		return []byte{0x82, n, byte(v[1]), byte(v[4]), byte(v[5]<<6 | 0x31 | v[6]<<1), byte(v[2]), byte(v[3])}, err
	case "noise_slide":
		p, s := byte(0xFF), byte(0xFF)
		if v[2] != keep {
			p = byte(v[2] << 4)
		}
		if v[3] != keep {
			s = byte(v[3] << 7)
		}
		return []byte{0x83, s, p, byte(v[0]), byte(v[1])}, nil
	case "triangle_slide":
		return []byte{0x84, byte(v[0])}, nil
	case "pulse_slide":
		return []byte{0x85, byte(v[0]), byte(v[1])}, nil
	case "noise_volume":
		return []byte{0x86, byte(v[0]), byte(v[1])}, nil
	default: // pulse_volume
		return []byte{0x87, byte(v[0]), byte(v[1])}, nil
	}
}
