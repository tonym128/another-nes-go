package nesconvert

import (
	"fmt"
	"math"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

// PageBytes: pix[y][x] (160x96, values 0-3) -> the runtime's page layout:
// 3840 bytes of planes, then at $F00 the 240-byte tile palette map
// (palette << 6). tools/awnes.py page_bytes.
func PageBytes(pix [96][160]int, tpal []int) []byte {
	out := make([]byte, 0xF00+240)
	for y := 0; y < 96; y++ {
		base := (y/8)*320 + (y%8)*40
		for tx := 0; tx < 20; tx++ {
			b0, b1 := 0, 0
			for i := 0; i < 8; i++ {
				v := pix[y][tx*8+i]
				b0 |= (v & 1) << (7 - i)
				b1 |= ((v >> 1) & 1) << (7 - i)
			}
			out[base+tx] = byte(b0)
			out[base+20+tx] = byte(b1)
		}
	}
	if len(tpal) > 0 {
		for i, p := range tpal {
			out[0xF00+i] = byte(p << 6)
		}
	}
	return out
}

// BitmapMainColour: the most common VM colour of a 320x200 4-plane bitmap
// (sampling every 7th byte), or false for short data. tools/awnes.py
// bitmap_main_colour.
func BitmapMainColour(data []byte) (int, bool) {
	if len(data) < 32000 {
		return 0, false
	}
	var count [16]int
	for o := 0; o < 8000; o += 7 {
		for bit := 0; bit < 8; bit++ {
			c := 0
			for p := 0; p < 4; p++ {
				c += ((int(data[p*8000+o]) >> bit) & 1) << p
			}
			count[c]++
		}
	}
	best := 0
	for c := 1; c < 16; c++ {
		if count[c] > count[best] {
			best = c
		}
	}
	return best, true
}

// OfferEntry is one palette slot's colour; Offer is the four palettes'
// slots in insertion order (index 0 is always the black backdrop).
type OfferEntry struct {
	I int
	V awbase.RGB
}

type Offer [4][]OfferEntry

// DefaultOffer builds the offer from a part-wide LUT and the mean colours.
func DefaultOffer(lut [16]int, mean [16]awbase.RGB) Offer {
	var off Offer
	for pi := 0; pi < 4; pi++ {
		off[pi] = []OfferEntry{{0, awbase.RGB{0, 0, 0}}}
		for ii := 1; ii <= 3; ii++ {
			var mem []int
			for c := 0; c < 16; c++ {
				if lut[c]>>6 == pi && lut[c]&3 == ii {
					mem = append(mem, c)
				}
			}
			if len(mem) == 0 {
				for c := 0; c < 16; c++ {
					if lut[c]&3 == ii && lut[c]>>6 == 0 {
						mem = append(mem, c)
					}
				}
			}
			if len(mem) > 0 {
				var v awbase.RGB
				for i := 0; i < 3; i++ {
					terms := make([]float64, len(mem))
					for j, c := range mem {
						terms[j] = mean[c][i]
					}
					v[i] = awbase.PySum(terms) / float64(len(mem))
				}
				off[pi] = append(off[pi], OfferEntry{ii, v})
			}
		}
	}
	return off
}

// ConvertBitmap: a 320x200 4-plane bitmap -> a page. Each NES pixel is the
// average colour of the VM pixels it covers; each 8x8 tile takes the palette
// that shows it best, and the pixels are error-diffusion dithered with that
// palette's 4 colours. tools/awnes.py convert_bitmap (the nes/pals/used
// arguments of the Python are dead).
func ConvertBitmap(data []byte, lut [16]int, mean [16]awbase.RGB, offer *Offer) ([]byte, error) {
	if len(data) < 32000 {
		return nil, fmt.Errorf("bitmap resource is %d bytes, expected 32000", len(data))
	}
	px := func(x, y int) int {
		o := y*40 + (x >> 3)
		bit := 7 - (x & 7)
		c := 0
		for p := 0; p < 4; p++ {
			c += ((int(data[p*8000+o]) >> bit) & 1) << p
		}
		return c
	}
	// target colours: VM pixels averaged over each 2 x ~2 cell
	tgt := make([][160][3]float64, 96)
	for y := 0; y < 96; y++ {
		y0 := int(float64(y) * 200 / 96)
		y1 := max(int(float64(y)*200/96)+1, int(float64(y+1)*200/96))
		for x := 0; x < 160; x++ {
			var ch [3][]float64
			m := 0
			for _, dx := range [2]int{0, 1} {
				for sy := y0; sy < min(200, y1); sy++ {
					c := mean[px(x*2+dx, sy)]
					for i := 0; i < 3; i++ {
						ch[i] = append(ch[i], c[i])
					}
					m++
				}
			}
			for i := 0; i < 3; i++ {
				tgt[y][x][i] = awbase.PySum(ch[i]) / float64(m)
			}
		}
	}
	off := DefaultOffer(lut, mean)
	if offer != nil {
		off = *offer
	}
	// tile palettes: the palette showing the tile's cells best
	tpal := make([]int, 0, 240)
	for ty := 0; ty < 12; ty++ {
		for tx := 0; tx < 20; tx++ {
			bestPi, bestS := 0, math.Inf(1)
			for pi := 0; pi < 4; pi++ {
				var terms []float64
				for j := 0; j < 8; j++ {
					for i := 0; i < 8; i++ {
						var cell awbase.RGB
						for q := 0; q < 3; q++ {
							cell[q] = tgt[ty*8+j][tx*8+i][q]
						}
						m := math.Inf(1)
						for _, o := range off[pi] {
							if e := errF(cell, o.V); e < m {
								m = e
							}
						}
						terms = append(terms, m)
					}
				}
				s := awbase.PySum(terms)
				if s < bestS {
					bestPi, bestS = pi, s
				}
			}
			tpal = append(tpal, bestPi)
		}
	}
	var pix [96][160]int
	work := tgt
	for y := 0; y < 96; y++ {
		for x := 0; x < 160; x++ {
			pi := tpal[(y/8)*20+x/8]
			c := work[y][x]
			bestI, bestE := off[pi][0].I, errF(c, off[pi][0].V)
			chosen := off[pi][0].V
			for _, o := range off[pi][1:] {
				if e := errF(c, o.V); e < bestE {
					bestI, bestE, chosen = o.I, e, o.V
				}
			}
			pix[y][x] = bestI
			e := [3]float64{c[0] - chosen[0], c[1] - chosen[1], c[2] - chosen[2]}
			for _, d := range [][3]int{{1, 0, 7}, {-1, 1, 3}, {0, 1, 5}, {1, 1, 1}} {
				xx, yy := x+d[0], y+d[1]
				if 0 <= xx && xx < 160 && yy < 96 {
					for i := 0; i < 3; i++ {
						work[yy][xx][i] += e[i] * float64(d[2]) / 16 * 0.75
					}
				}
			}
		}
	}
	return PageBytes(pix, tpal), nil
}
