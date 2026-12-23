package nesconvert

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tonym128/another-nes-go/internal/awbase"
	"github.com/tonym128/another-nes-go/internal/awvm"
	"github.com/tonym128/another-nes-go/internal/colourplan"
)

// SkipSpec is one "hold Start to skip" entry.
type SkipSpec struct{ From, To int }

// Config is the parsed JSON config (tools/awnes.py's cfg, plus the ordered
// initial_vars the ROM's directory bytes depend on).
type Config struct {
	Dir            string
	Parts          map[int][4]int
	HasParts       bool
	FirstPart      int
	HasFirstPart   bool
	ColourPlans    bool
	Bake           bool // draw zoom-1 shapes from baked scanlines (internal/bake)
	BakeMerge      bool // ... and merge runs of fixed-position draws
	BakeExact      bool // ... but only shapes never drawn at a variable position
	DPCMSFX        bool
	SoundPatches   bool               // use the patches made by hand for Another World's sounds
	PatchFile      string             // the game's own patches instead (relative to Dir)
	MaxDrops       int                // pictures dropped in a row before one is shown anyway
	SelectPart     int                // the part the Select button goes to, 0: none
	Colours        *colourplan.Tuning // nil: the default
	ProfileSeconds float64
	ProfileDemo3   bool
	ProfileWalkers bool
	Keys           []string // recorded input to profile with (relative to Dir)
	KillVars       []awvm.IVar
	StringsPath    string
	InitialVars    []awvm.IVar
	SkipIntro      *SkipSpec
	SkipParts      map[int]int
}

// ParseConfig reads the config JSON. dir is the config's directory (_dir),
// used to resolve the relative strings path.
func ParseConfig(raw []byte, dir string) (*Config, error) {
	cfg := &Config{
		Dir: dir, ProfileSeconds: 400, ColourPlans: true, ProfileDemo3: true, ProfileWalkers: true,
		SkipParts: map[int]int{}, MaxDrops: 2,
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("config is not a JSON object")
	}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		k, ok := kt.(string)
		if !ok {
			return nil, fmt.Errorf("config key is not a string")
		}
		switch k {
		case "parts":
			var raw json.RawMessage
			if err := dec.Decode(&raw); err != nil {
				return nil, err
			}
			m, err := awbase.Object(raw)
			if err != nil {
				return nil, err
			}
			cfg.Parts = map[int][4]int{}
			for pk, pv := range m {
				pid, err := awbase.ParseNum(pk)
				if err != nil {
					return nil, fmt.Errorf("parts key %q: %w", pk, err)
				}
				list, ok := pv.([]any)
				if !ok || len(list) != 4 {
					return nil, fmt.Errorf("parts[%q] is not a 4-element list", pk)
				}
				var res [4]int
				for i, x := range list {
					res[i], err = awbase.ParseNum(x)
					if err != nil {
						return nil, fmt.Errorf("parts[%q][%d]: %w", pk, i, err)
					}
				}
				cfg.Parts[pid] = res
			}
			cfg.HasParts = true
		case "first_part":
			var v any
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			cfg.FirstPart, err = awbase.ParseNum(v)
			if err != nil {
				return nil, err
			}
			cfg.HasFirstPart = true
		case "colour_plans":
			var v any
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			cfg.ColourPlans = awbase.Truthy(v, true)
		case "dpcm_sfx":
			var v any
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			cfg.DPCMSFX = awbase.Truthy(v, false)
		case "profile_seconds":
			var v any
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			f, ok := awbase.Num(v)
			if !ok {
				return nil, fmt.Errorf("profile_seconds is not a number")
			}
			cfg.ProfileSeconds = f
		case "profile_demo3":
			var v any
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			cfg.ProfileDemo3 = awbase.Truthy(v, true)
		case "profile_walkers":
			var v any
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			cfg.ProfileWalkers = awbase.Truthy(v, true)
		case "sound_patches":
			var v any
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			switch v := v.(type) {
			case bool:
				cfg.SoundPatches = v
			case string:
				cfg.PatchFile = v
				if !filepath.IsAbs(v) {
					cfg.PatchFile = filepath.Join(dir, v)
				}
			default:
				return nil, fmt.Errorf("sound_patches is neither true, false nor a file")
			}
		case "max_drops":
			if err := dec.Decode(&cfg.MaxDrops); err != nil {
				return nil, err
			}
			if cfg.MaxDrops < 0 || cfg.MaxDrops > 255 {
				return nil, fmt.Errorf("max_drops is %d, not 0 to 255", cfg.MaxDrops)
			}
		case "select_part":
			if err := dec.Decode(&cfg.SelectPart); err != nil {
				return nil, err
			}
		case "colour_plan":
			t := colourplan.DefaultTuning()
			v := struct {
				Palette  string
				Merge    *float64
				Power    *float64
				ByTime   *bool `json:"by_time"`
				Weight   *map[int]float64
				Parts    *map[int]map[int]float64 `json:"part_weight"`
				Coloured *[]int                   `json:"backdrop_parts"`
			}{Merge: &t.Merge, Power: &t.Power, ByTime: &t.ByTime, Weight: &t.Weight, Parts: &t.Parts, Coloured: &t.Coloured}
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			t.Mesen = v.Palette == "mesen"
			cfg.Colours = &t
		case "profile_keys":
			var v []string
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			for _, k := range v {
				if !filepath.IsAbs(k) {
					k = filepath.Join(dir, k)
				}
				cfg.Keys = append(cfg.Keys, k)
			}
		case "kill_vars":
			var v map[string]any
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			for kk, vv := range v {
				k, err := awbase.ParseNum(kk)
				if err != nil {
					return nil, err
				}
				n, ok := awbase.Num(vv)
				if !ok {
					return nil, fmt.Errorf("kill_vars[%q] is not a number", kk)
				}
				cfg.KillVars = append(cfg.KillVars, awvm.IVar{K: k, V: int(n)})
			}
		case "strings":
			var v string
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			cfg.StringsPath = v
		case "initial_vars":
			var raw json.RawMessage
			if err := dec.Decode(&raw); err != nil {
				return nil, err
			}
			kvs, err := awbase.OrderedObject(raw)
			if err != nil {
				return nil, err
			}
			for _, kv := range kvs {
				kk, err := awbase.ParseNum(kv.K)
				if err != nil {
					return nil, fmt.Errorf("initial_vars key %q: %w", kv.K, err)
				}
				vv, err := awbase.ParseNum(kv.V)
				if err != nil {
					return nil, fmt.Errorf("initial_vars[%q]: %w", kv.K, err)
				}
				cfg.InitialVars = append(cfg.InitialVars, awvm.IVar{K: kk, V: vv})
			}
		case "skip_intro":
			var v any
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
			if awbase.Truthy(v, false) {
				m, ok := v.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("skip_intro is not an object")
				}
				from, err := awbase.ParseNum(m["from"])
				if err != nil {
					return nil, err
				}
				to, err := awbase.ParseNum(m["to"])
				if err != nil {
					return nil, err
				}
				cfg.SkipIntro = &SkipSpec{from, to}
			}
		case "skip_parts":
			var raw json.RawMessage
			if err := dec.Decode(&raw); err != nil {
				return nil, err
			}
			m, err := awbase.Object(raw)
			if err != nil {
				return nil, err
			}
			for pk, pv := range m {
				kk, err := awbase.ParseNum(pk)
				if err != nil {
					return nil, err
				}
				vv, err := awbase.ParseNum(pv)
				if err != nil {
					return nil, err
				}
				cfg.SkipParts[kk] = vv
			}
		default:
			var v any
			if err := dec.Decode(&v); err != nil {
				return nil, err
			}
		}
	}
	return cfg, nil
}

// LoadStrings reads the config's strings JSON ({"0x001": "TEXT", ...}).
// An empty path gives an empty table; a missing file is an error (as the
// Python's open() is).
func LoadStrings(cfg *Config) (map[int]string, error) {
	out := map[int]string{}
	if cfg.StringsPath == "" {
		return out, nil
	}
	sp := cfg.StringsPath
	if !filepath.IsAbs(sp) && cfg.Dir != "" {
		sp = filepath.Join(cfg.Dir, sp)
	}
	raw, err := os.ReadFile(sp)
	if err != nil {
		return nil, fmt.Errorf("open %s: no such file or directory", sp)
	}
	m, err := awbase.Object(raw)
	if err != nil {
		return nil, err
	}
	for k, v := range m {
		kk, err := awbase.ParseNum(k)
		if err != nil {
			return nil, err
		}
		s, _ := v.(string)
		out[kk] = s
	}
	return out, nil
}
