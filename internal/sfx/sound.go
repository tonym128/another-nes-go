package sfx

import (
	"math"
	"sort"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

// The sound analyser: a VM PCM sound resource -> a 4-byte NES synth
// descriptor (tools/awnes.py convert_sound), used when a resource has no
// handcrafted patch.
const (
	cpuHz    = 1789773
	sfxRefFr = 20     // canonical mid-rate index in the VM's 0..39 semitone table
	sfxRefSR = 0x293F // 10559 Hz at freq index 20
)

// sfxTimer: the 2A03 timer value for a note (tools/awnes.py _sfx_timer).
func sfxTimer(note int) int {
	f := 55.0 * math.Pow(2.0, float64(note)/12.0)
	t := int(awbase.PyRound(float64(cpuHz)/(16.0*f))) - 1
	return max(8, min(0x7FF, t))
}

type mag struct{ f, v float64 }

// windowStats: peak frequency, spectral centroid, spectral flatness and
// top-4 power share of a segment (tools/awnes.py _window_stats).
func windowStats(seg []int, sr float64) (peakF, centroid, flatness, topPow float64) {
	n := len(seg)
	if n < 16 {
		return 0, 0, 1.0, 0.0
	}
	step := max(1, n/256)
	var s []int
	for i := 0; i < n; i += step {
		s = append(s, seg[i])
	}
	sr2 := sr / float64(step)
	m := len(s)
	mean := 0.0
	for _, v := range s {
		mean += float64(v)
	}
	mean /= float64(m)
	x := make([]float64, m)
	for i, v := range s {
		x[i] = (float64(v) - mean) * (0.5 - 0.5*math.Cos(2.0*math.Pi*float64(i)/float64(m)))
	}
	sq2 := make([]float64, len(x))
	for i, v := range x {
		sq2[i] = v * v
	}
	if awbase.PySum(sq2) < 1e-6 {
		return 0, 0, 1.0, 0.0
	}
	var mags []mag
	for k := 1; k < m/2; k++ {
		f := float64(k) * sr2 / float64(m)
		reTerms := make([]float64, m)
		imTerms := make([]float64, m)
		for i := 0; i < m; i++ {
			ang := 2.0 * math.Pi * float64(k) * float64(i) / float64(m)
			reTerms[i] = x[i] * math.Cos(ang)
			imTerms[i] = -x[i] * math.Sin(ang)
		}
		re, im := awbase.PySum(reTerms), awbase.PySum(imTerms)
		mags = append(mags, mag{f, math.Hypot(re, im)})
	}
	valid := make([]mag, 0, len(mags))
	for _, p := range mags {
		if p.f >= 50.0 {
			valid = append(valid, p)
		}
	}
	if len(valid) == 0 {
		valid = mags
	}
	best := valid[0]
	for _, p := range valid[1:] {
		if p.v > best.v {
			best = p
		}
	}
	peakF = best.f
	magsV := make([]float64, len(mags))
	magsFV := make([]float64, len(mags))
	for i, p := range mags {
		magsV[i] = p.v
		magsFV[i] = p.f * p.v
	}
	totM := awbase.PySum(magsV) + 1e-9
	centroid = awbase.PySum(magsFV) / totM
	pows := make([]float64, len(mags))
	for i, p := range mags {
		pows[i] = p.v*p.v + 1e-12
	}
	sumP := awbase.PySum(pows)
	logs := make([]float64, len(pows))
	for i, p := range pows {
		logs[i] = math.Log(p)
	}
	geo := math.Exp(awbase.PySum(logs) / float64(len(pows)))
	flatness = geo / (sumP / float64(len(pows)))
	sorted := append([]float64(nil), pows...)
	sort.Sort(sort.Reverse(sort.Float64Slice(sorted)))
	topPow = awbase.PySum(sorted[:min(4, len(sorted))]) / (sumP + 1e-9)
	return peakF, centroid, flatness, topPow
}

// clampF is Python's max(lo, min(hi, x)).
func clampF(x, lo, hi float64) float64 { return max(lo, min(hi, x)) }

// ConvertSound analyses a VM PCM sound resource into the 4-byte NES synth
// descriptor (note0+32, dur_frames, sweep_u8, flags); false for empty or
// silent samples. tools/awnes.py convert_sound.
func ConvertSound(raw []byte) ([]byte, bool) {
	if len(raw) < 16 {
		return nil, false
	}
	llen := awbase.Be16(raw[2:4])
	isLoop := llen > 0
	pcm := make([]int, len(raw)-8)
	for i, b := range raw[8:] {
		v := int(b)
		if v >= 128 {
			v -= 256
		}
		pcm[i] = v
	}
	n := len(pcm)
	if n < 16 {
		return nil, false
	}
	mx := 0
	for _, x := range pcm {
		if v := abs(x); v > mx {
			mx = v
		}
	}
	if mx < 4 {
		return nil, false
	}
	thr := max(2.0, float64(mx)*0.12)
	i0 := 0
	for i, x := range pcm {
		if float64(abs(x)) >= thr {
			i0 = i
			break
		}
	}
	jEnd := 0
	for i := 0; i < n; i++ {
		if float64(abs(pcm[n-1-i])) >= thr {
			jEnd = i
			break
		}
	}
	i1 := n - jEnd
	active := pcm[i0:max(i0+16, i1)]
	na := len(active)
	durMS := float64(na) / float64(sfxRefSR) * 1000.0

	w := min(512, na)
	stepO := max(1, w/2)
	bestOff, bestSum := 0, -1.0
	for o := 0; o < max(1, na-w+1); o += stepO {
		s := 0.0
		for q := 0; q < w; q++ {
			v := float64(active[o+q])
			s += v * v
		}
		if bestSum < 0 || s > bestSum {
			bestOff, bestSum = o, s
		}
	}
	rmsPeak := math.Sqrt(bestSum / float64(w))

	pf0, c0, _, _ := windowStats(active[:w], sfxRefSR)
	pfm, cm, flm, tnm := windowStats(active[bestOff:bestOff+w], sfxRefSR)
	pf1, c1, _, _ := windowStats(active[max(0, na-w):], sfxRefSR)

	eFirst := rmsOf(active[:max(1, na/3)])
	eLast := rmsOf(active[2*na/3:])
	decaying := eLast < eFirst*0.65

	gain := max(1, min(15, int(awbase.PyRound(15.0*math.Pow(rmsPeak/110.0, 0.55)))))

	var dur int
	if isLoop {
		dur = max(8, min(16, int(awbase.PyRound(durMS/150.0))))
	} else {
		dur = max(2, min(28, int(awbase.PyRound(durMS/16.67))))
		if dur > 20 && !decaying {
			dur = 20
		}
	}

	isPureTone := flm < 0.02 && tnm > 0.85 && pfm >= 120.0
	isTonal := flm < 0.08 && tnm > 0.65
	isLow := cm < 650.0 || (pfm < 220.0 && tnm > 0.55)

	var timbre, decayMode int
	var fStart, fEnd float64
	switch {
	case isLoop:
		timbre = 3
		fStart = pfm
		if pfm > 300.0 {
			fStart = cm * 0.3
		}
		fStart = clampF(fStart, 55.0, 260.0)
		fEnd = fStart * 0.94
		decayMode = 3
	case isPureTone || (isTonal && !isLow):
		if flm < 0.02 {
			timbre = 2
		} else {
			timbre = 1
		}
		fStart = clampF(pfm, 80.0, 2800.0)
		if pf0 > 60 && pf1 > 60 && math.Abs(math.Log2(pf1/pf0)) > 0.25 {
			fStart = clampF(pf0, 80.0, 2800.0)
			fEnd = clampF(pf1, 60.0, 2800.0)
		} else {
			fEnd = fStart
		}
		if !decaying && dur >= 6 {
			decayMode = 2
		} else {
			decayMode = 1
		}
	case isLow:
		timbre = 3
		fStart = pfm
		if pfm < 45 {
			fStart = cm * 0.4
		}
		fStart = clampF(fStart, 45.0, 380.0)
		switch {
		case decaying:
			fStart = max(fStart, min(300.0, c0*0.35))
			fEnd = max(35.0, fStart*0.55)
		case pf0 > 40 && pf1 > 40 && math.Abs(math.Log2(pf1/pf0)) > 0.2:
			fStart = clampF(pf0, 45.0, 380.0)
			fEnd = clampF(pf1, 35.0, 380.0)
		default:
			fEnd = fStart * 0.90
		}
		if dur <= 5 {
			decayMode = 0
		} else {
			decayMode = 1
		}
	default:
		switch {
		case dur <= 4:
			timbre = 0
			fStart = clampF(cm*0.60, 140.0, 2000.0)
			fEnd = fStart * 0.65
			decayMode = 0
		case decaying && dur >= 12 && rmsPeak >= 50:
			timbre = 3
			fStart = clampF(cm*0.15, 90.0, 260.0)
			fEnd = max(38.0, fStart*0.38)
			decayMode = 1
		default:
			if flm > 0.25 {
				timbre = 0
			} else {
				timbre = 1
			}
			fStart = clampF(c0*0.42, 120.0, 1600.0)
			fEnd = clampF(c1*0.32, 70.0, 1600.0)
			if math.Abs(fEnd-fStart) < fStart*0.15 {
				fEnd = fStart * 0.65
			}
			if dur <= 8 {
				decayMode = 0
			} else {
				decayMode = 1
			}
		}
	}

	octAdj := 0
	if timbre == 3 {
		octAdj = 12
	}
	note20 := int(awbase.PyRound(12.0*math.Log2(max(27.5, fStart)/55.0))) + octAdj
	note0 := max(-32, min(71, note20-sfxRefFr))
	tStart := sfxTimer(max(0, min(71, note20)))
	noteEnd := int(awbase.PyRound(12.0*math.Log2(max(27.5, fEnd)/55.0))) + octAdj
	tEnd := sfxTimer(max(0, min(71, noteEnd)))
	sweep := max(-64, min(64, int(awbase.PyRound(float64(tEnd-tStart)/float64(max(1, dur))))))
	flags := (timbre << 6) | (decayMode << 4) | (gain & 0x0F)
	return []byte{byte(note0 + 32), byte(dur), byte(sweep), byte(flags)}, true
}

func rmsOf(seg []int) float64 {
	if len(seg) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range seg {
		s += float64(x) * float64(x)
	}
	return math.Sqrt(s / float64(len(seg)))
}
