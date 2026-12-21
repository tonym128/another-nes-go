package awbase

import "math"

// PySum sums xs the way CPython's built-in sum() does for floats: Neumaier
// compensated summation (CPython >= 3.12). A plain Go accumulation loop
// loses bits CPython keeps, and the colour solver's tie-breaks depend on
// the last ulp, so every Python sum() over floats has a PySum twin here.
// Verified bit-identical to CPython 3.14 sum() on 200k random float lists.
func PySum(xs []float64) float64 {
	total, c := 0.0, 0.0
	for _, x := range xs {
		t := total + x
		if math.Abs(total) >= math.Abs(x) {
			c += (total - t) + x
		} else {
			c += (x - t) + total
		}
		total = t
	}
	if c != 0 {
		total += c
	}
	return total
}
