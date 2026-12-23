// Package awbase holds the pieces of the Another World VM format shared by
// the converter and the colour-profile VM run: constants, the demo file
// tables, the NES colour tables and small numeric helpers that mirror the
// Python tools byte for byte.
package awbase

import (
	"math"
	"strconv"
	"strings"
)

// Bank is the PRG bank size in bytes.
const Bank = 0x2000

// 8 KB bank layout of the ROM: 0 util, 1-4 upload code, 5 directory,
// 6.. data, last fixed.
const (
	UtilBank   = 0
	UploadBank = 1
	DirBank    = 5
	ExtBank    = 6
	FirstData  = 7
)

// The NES window: 160x96 in 8x8 tiles.
const (
	ScrW   = 160
	ScrH   = 96
	TilesW = 20
)

// MEMLIST resource types.
const (
	RTSound    = 0
	RTMusic    = 1
	RTBitmap   = 2
	RTPalette  = 3
	RTBytecode = 4
	RTPoly     = 5
	RTPoly2    = 6
)

// PartRes is one part's resource numbers: palette, bytecode, polygons and
// (optionally) a second polygon set.
type PartRes struct {
	PID                    int
	Pal, Code, Poly, Poly2 int
}

// DefaultParts: resource numbers per part in the DOS release's MEMLIST (a
// file-layout table, the same one every engine for this format uses).
var DefaultParts = []PartRes{
	{16000, 0x14, 0x15, 0x16, 0x00},
	{16001, 0x17, 0x18, 0x19, 0x00},
	{16002, 0x1A, 0x1B, 0x1C, 0x11},
	{16003, 0x1D, 0x1E, 0x1F, 0x11},
	{16004, 0x20, 0x21, 0x22, 0x11},
	{16005, 0x23, 0x24, 0x25, 0x00},
	{16006, 0x26, 0x27, 0x28, 0x11},
	{16007, 0x29, 0x2A, 0x2B, 0x11},
	{16008, 0x7D, 0x7E, 0x7F, 0x00},
	{16009, 0x7D, 0x7E, 0x7F, 0x00},
}

// RGB is a colour as three 0-255-ish channels (the VM palettes hold
// 4-bit values times 17).
type RGB [3]float64

// NESRGB: NES 2C02 colours (a common emulator palette), index -> RGB.
var NESRGB = [64][3]int{
	{84, 84, 84}, {0, 30, 116}, {8, 16, 144}, {48, 0, 136}, {68, 0, 100}, {92, 0, 48}, {84, 4, 0}, {60, 24, 0},
	{32, 42, 0}, {8, 58, 0}, {0, 64, 0}, {0, 60, 0}, {0, 50, 60}, {0, 0, 0}, {0, 0, 0}, {0, 0, 0},
	{152, 150, 152}, {8, 76, 196}, {48, 50, 236}, {92, 30, 228}, {136, 20, 176}, {160, 20, 100}, {152, 34, 32}, {120, 60, 0},
	{84, 90, 0}, {40, 114, 0}, {8, 124, 0}, {0, 118, 40}, {0, 102, 120}, {0, 0, 0}, {0, 0, 0}, {0, 0, 0},
	{236, 238, 236}, {76, 154, 236}, {120, 124, 236}, {176, 98, 236}, {228, 84, 236}, {236, 88, 180}, {236, 106, 100}, {212, 136, 32},
	{160, 170, 0}, {116, 196, 0}, {76, 208, 32}, {56, 204, 108}, {56, 180, 204}, {60, 60, 60}, {0, 0, 0}, {0, 0, 0},
	{236, 238, 236}, {168, 204, 236}, {188, 188, 236}, {212, 178, 236}, {236, 174, 236}, {236, 174, 212}, {236, 180, 176}, {228, 196, 144},
	{204, 210, 120}, {180, 222, 120}, {168, 226, 144}, {152, 226, 180}, {160, 214, 228}, {160, 162, 160}, {0, 0, 0}, {0, 0, 0},
}

// NESChoices: the NES colours a plan may pick (the pure blacks and the two
// most washed-out greys are excluded).
var NESChoices = []int{
	0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0A, 0x0B, 0x0C,
	0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17, 0x18, 0x19, 0x1A, 0x1B, 0x1C,
	0x20, 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x29, 0x2A, 0x2B, 0x2C, 0x2D,
	0x30, 0x31, 0x32, 0x33, 0x34, 0x35, 0x36, 0x37, 0x38, 0x39, 0x3A, 0x3B, 0x3C, 0x3D,
}

func init() {
	skip := map[int]bool{0x0D: true, 0x0E: true, 0x1D: true, 0x1E: true, 0x1F: true,
		0x2E: true, 0x2F: true, 0x3E: true, 0x3F: true, 0x20: true}
	NESChoices = NESChoices[:0]
	for i := 0; i < 64; i++ {
		if !skip[i] {
			NESChoices = append(NESChoices, i)
		}
	}
}

// S16 wraps v to a signed 16-bit value, as the VM's variables do.
func S16(v int) int {
	v &= 0xFFFF
	if v&0x8000 != 0 {
		v -= 0x10000
	}
	return v
}

// Lum: the perceptual brightness the colour tools sort by.
func Lum(c RGB) float64 {
	return 0.299*c[0] + 0.587*c[1] + 0.114*c[2]
}

// Hue: the colour's hue in degrees; greys (spread < 0.08) return -1 so they
// sort first, as in the Python tools.
func Hue(c RGB) float64 {
	r, g, b := c[0]/255, c[1]/255, c[2]/255
	mx, mn := r, r
	if g > mx {
		mx = g
	}
	if b > mx {
		mx = b
	}
	if g < mn {
		mn = g
	}
	if b < mn {
		mn = b
	}
	if mx-mn < 0.08 {
		return -1.0 // greys sort first
	}
	var h float64
	switch {
	case mx == r:
		h = PMod((g-b)/(mx-mn), 6)
	case mx == g:
		h = (b-r)/(mx-mn) + 2
	default:
		h = (r-g)/(mx-mn) + 4
	}
	return h * 60
}

// PMod is Python's float modulo: the result takes the sign of the divisor.
func PMod(x, y float64) float64 {
	m := math.Mod(x, y)
	if m != 0 && (m < 0) != (y < 0) {
		m += y
	}
	return m
}

// PyRound rounds half to even, like Python's round() on a float.
func PyRound(x float64) float64 {
	f := math.Floor(x)
	r := x - f
	if r > 0.5 {
		return f + 1
	}
	if r < 0.5 {
		return f
	}
	// exactly .5: to the even neighbour
	if int64(f)%2 == 0 {
		return f
	}
	return f + 1
}

// ParseNum is the config's parse_num: JSON numbers as they are, strings in
// any base ("0x17", "16001").
func ParseNum(v any) (int, error) {
	switch x := v.(type) {
	case int:
		return x, nil
	case int64:
		return int(x), nil
	case float64:
		return int(x), nil
	case jsonNumber:
		return strconv.Atoi(x.String())
	case string:
		s := strings.TrimSpace(x)
		n, err := strconv.ParseInt(s, 0, 64)
		if err != nil {
			// Python's int(v, 0) also accepts e.g. "+5"; strconv does too.
			return 0, err
		}
		return int(n), nil
	}
	return 0, &NumError{v}
}

// NumError reports a config value that is not a number.
type NumError struct{ V any }

func (e *NumError) Error() string { return "not a number: " + sprint(e.V) }

// Truthy: Python truthiness for config flags (false/0/"" are off).
func Truthy(v any, def bool) bool {
	if v == nil {
		return def
	}
	switch x := v.(type) {
	case bool:
		return x
	case int:
		return x != 0
	case int64:
		return x != 0
	case float64:
		return x != 0
	case jsonNumber:
		f, err := x.Float64()
		return err == nil && f != 0
	case string:
		return x != ""
	case map[string]any:
		return len(x) > 0
	case []any:
		return len(x) > 0
	}
	return true
}
