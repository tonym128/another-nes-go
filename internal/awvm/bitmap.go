package awvm

import "github.com/tonym128/another-nes-go/internal/awbase"

// DecodeBitmap: a 320x200 4-plane bitmap -> 160x96 VM colours (the colour
// most of each 2x1 cell has). Port of tools/awvm.py decode_bitmap.
func DecodeBitmap(data []byte) []byte {
	out := make([]byte, awbase.ScrW*awbase.ScrH)
	if len(data) < 32000 {
		return out
	}
	for y := 0; y < awbase.ScrH; y++ {
		sy := int(float64(y)*200/float64(awbase.ScrH)) + 1
		for x := 0; x < awbase.ScrW; x++ {
			// counts, in first-seen order: max() takes the first maximum
			var counts [16]int
			var order []int
			for _, sx := range [2]int{x * 2, x*2 + 1} {
				o := sy*40 + (sx >> 3)
				bit := 7 - (sx & 7)
				c := 0
				for p := 0; p < 4; p++ {
					b := byte(0)
					if o < len(data) {
						b = data[p*8000+o]
					}
					c += ((int(b) >> bit) & 1) << p
				}
				if counts[c] == 0 {
					order = append(order, c)
				}
				counts[c]++
			}
			best := order[0]
			for _, c := range order[1:] {
				if counts[c] > counts[best] {
					best = c
				}
			}
			out[y*awbase.ScrW+x] = byte(best)
		}
	}
	return out
}
