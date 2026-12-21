package sfx

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

// NES 2A03 NTSC DMC hardware constants.
const (
	dmcCPUHz     = 1789772.7272727273
	dmcAlign     = 64   // $4012 addresses samples in 64-byte steps
	dmcLenUnit   = 16   // $4013 encodes length as (lenUnit * L) + 1
	dmcMaxLen    = 4081 // (255 * 16) + 1 bytes per single transfer
	dmcInitLevel = 64   // $40 center DAC level (0..127)
	dmcBankSize  = awbase.Bank
)

// DPCM behaviour flags stored in the upper nibble of DIR_DPCM's rate_flags byte.
const (
	DPCMSuppressSynth byte = 0x80 // pure DPCM (voices/screams): mute pulse/tri/noise
	DPCMLayerSynth    byte = 0x40 // layered DPCM (explosions/lasers/roars): soft synth underneath
)

// DMCPeriods is the NTSC 2A03 DMC period table (CPU cycles per output bit).
var DMCPeriods = [16]int{
	428, 380, 340, 320, 286, 254, 226, 214,
	190, 160, 142, 128, 106, 84, 72, 54,
}

// DMCRateHz returns the NTSC bit/sample rate in Hz for DMC rate index 0..15.
func DMCRateHz(rateIdx int) float64 {
	if rateIdx < 0 {
		rateIdx = 0
	} else if rateIdx > 15 {
		rateIdx = 15
	}
	return dmcCPUHz / float64(DMCPeriods[rateIdx])
}

// HeroDPCMSpec describes one iconic sound resource selected for 2A03 DPCM.
type HeroDPCMSpec struct {
	Res      int
	Name     string
	Expected int  // approximate raw resource length for sanity check (+/-40%, min +/-300 B)
	MaxRate  int  // preferred NTSC DMC rate index (stepped down if needed to fit <= 4081 B)
	Flags    byte // DPCMSuppressSynth or DPCMLayerSynth
}

// HeroDPCMSpecs lists the 28 iconic hero SFX resource entries (27 unique
// waveforms; 0x6C shares 0x4B's water splash and is deduplicated during packing).
var HeroDPCMSpecs = []HeroDPCMSpec{
	{Res: 0x09, Name: "Ferrari rev & tire skid", Expected: 11190, MaxRate: 0x0C, Flags: DPCMLayerSynth},
	{Res: 0x0A, Name: "Thunderclap / lightning explosion", Expected: 11188, MaxRate: 0x0C, Flags: DPCMLayerSynth},
	{Res: 0x0E, Name: "Earthquake / thunder roll", Expected: 5104, MaxRate: 0x0D, Flags: DPCMLayerSynth},
	{Res: 0x0F, Name: "Heavy boom / teleport thud", Expected: 1950, MaxRate: 0x0D, Flags: DPCMLayerSynth},
	{Res: 0x2D, Name: "Lester death scream", Expected: 7684, MaxRate: 0x0D, Flags: DPCMSuppressSynth},
	{Res: 0x30, Name: "Black Beast roar", Expected: 13374, MaxRate: 0x0C, Flags: DPCMLayerSynth},
	{Res: 0x3E, Name: "Colossal beast crash", Expected: 8622, MaxRate: 0x0D, Flags: DPCMLayerSynth},
	{Res: 0x4B, Name: "Water splash", Expected: 5094, MaxRate: 0x0D, Flags: DPCMLayerSynth},
	{Res: 0x52, Name: "Alien laser pistol shot", Expected: 4130, MaxRate: 0x0D, Flags: DPCMLayerSynth},
	{Res: 0x56, Name: "Disintegration laser blast", Expected: 11330, MaxRate: 0x0C, Flags: DPCMLayerSynth},
	{Res: 0x57, Name: "Shield-buster plasma blast", Expected: 5420, MaxRate: 0x0D, Flags: DPCMLayerSynth},
	{Res: 0x5A, Name: "Crumbling rock / door smash", Expected: 8100, MaxRate: 0x0D, Flags: DPCMLayerSynth},
	{Res: 0x5D, Name: "Heavy plasma door blast", Expected: 5640, MaxRate: 0x0D, Flags: DPCMLayerSynth},
	{Res: 0x64, Name: "Alien guard hit grunt", Expected: 2724, MaxRate: 0x0D, Flags: DPCMSuppressSynth},
	{Res: 0x67, Name: "Metal cage crash", Expected: 4848, MaxRate: 0x0D, Flags: DPCMLayerSynth},
	{Res: 0x6B, Name: "Shattering glass cascade", Expected: 20934, MaxRate: 0x0B, Flags: DPCMLayerSynth},
	{Res: 0x6C, Name: "Water splash (alias 0x4B)", Expected: 5094, MaxRate: 0x0D, Flags: DPCMLayerSynth},
	{Res: 0x6F, Name: "Alien teleporter ray", Expected: 17500, MaxRate: 0x0C, Flags: DPCMLayerSynth},
	{Res: 0x70, Name: "Alien voice: A-LES-TA!", Expected: 3472, MaxRate: 0x0D, Flags: DPCMSuppressSynth},
	{Res: 0x71, Name: "Alien voice: NO!", Expected: 2532, MaxRate: 0x0D, Flags: DPCMSuppressSynth},
	{Res: 0x72, Name: "Alien voice: MOO-CHA-NA!", Expected: 6538, MaxRate: 0x0D, Flags: DPCMSuppressSynth},
	{Res: 0x73, Name: "Alien voice: MAI-TU-BA!", Expected: 9682, MaxRate: 0x0C, Flags: DPCMSuppressSynth},
	{Res: 0x74, Name: "Rockfall / explosive blast", Expected: 9264, MaxRate: 0x0D, Flags: DPCMLayerSynth},
	{Res: 0x75, Name: "Alien guard dying scream", Expected: 4886, MaxRate: 0x0D, Flags: DPCMSuppressSynth},
	{Res: 0x7A, Name: "Struggle gasp", Expected: 5240, MaxRate: 0x0D, Flags: DPCMSuppressSynth},
	{Res: 0x88, Name: "Cave creature groan / roar", Expected: 9340, MaxRate: 0x0D, Flags: DPCMLayerSynth},
	{Res: 0x8C, Name: "Tank cannon explosion", Expected: 17432, MaxRate: 0x0C, Flags: DPCMLayerSynth},
	{Res: 0x8E, Name: "Tank plasma blast", Expected: 16328, MaxRate: 0x0C, Flags: DPCMLayerSynth},
}

var heroDPCMByRes map[int]HeroDPCMSpec

func init() {
	heroDPCMByRes = make(map[int]HeroDPCMSpec, len(HeroDPCMSpecs))
	for _, spec := range HeroDPCMSpecs {
		heroDPCMByRes[spec.Res] = spec
	}
}

// LookupHeroDPCM returns the hero DPCM specification for resource res if it
// exists and raw looks like the expected non-silent PCM sample.
func LookupHeroDPCM(res int, raw []byte) (HeroDPCMSpec, bool) {
	spec, ok := heroDPCMByRes[res]
	if !ok || len(raw) < 16 {
		return HeroDPCMSpec{}, false
	}
	if spec.Expected > 0 {
		tol := max(300, int(float64(spec.Expected)*0.40))
		if abs(len(raw)-spec.Expected) > tol {
			return HeroDPCMSpec{}, false
		}
	}
	mx := 0
	for _, b := range raw[8:] {
		v := int(int8(b))
		if v < 0 {
			v = -v
		}
		if v > mx {
			mx = v
		}
	}
	if mx < 4 {
		return HeroDPCMSpec{}, false
	}
	return spec, true
}

// DPCMSample holds a single encoded 2A03 1-bit DPCM sample ready to pack.
type DPCMSample struct {
	Res     int
	Name    string
	RateIdx int
	Flags   byte
	Data    []byte // length is always 16*L + 1, <= 4081
}

// LenByte returns the value to write to $4013: (len(Data) - 1) / 16.
func (s DPCMSample) LenByte() byte {
	return byte((len(s.Data) - 1) / dmcLenUnit)
}

// EncodeHeroDPCM selects the highest DMC rate up to spec.MaxRate that fits
// within the 2A03 single-transfer 4081-byte limit and encodes raw into DPCM.
func EncodeHeroDPCM(spec HeroDPCMSpec, raw []byte) (DPCMSample, error) {
	maxRate := spec.MaxRate
	if maxRate <= 0 || maxRate > 15 {
		maxRate = 0x0C
	}
	active, err := extractActivePCM(raw)
	if err != nil {
		return DPCMSample{}, err
	}
	srcDur := float64(len(active)) / float64(sfxRefSR)
	chosen := 0
	for r := maxRate; r >= 0; r-- {
		// Reserve a short return-to-center tail (up to 64 bits).
		estBits := int(math.Ceil(srcDur*DMCRateHz(r))) + 64
		estBytes := (estBits + 7) / 8
		if estBytes <= dmcMaxLen {
			chosen = r
			break
		}
	}
	smp, err := encodeActiveDPCM(active, float64(sfxRefSR), chosen)
	if err != nil {
		return DPCMSample{}, err
	}
	smp.Res = spec.Res
	smp.Name = spec.Name
	smp.Flags = spec.Flags
	return smp, nil
}

// EncodeDPCM parses an AW PCM sound resource (8-byte header + signed 8-bit PCM)
// and encodes it as a 2A03 1-bit delta-modulated sample at rateIdx (0..15).
func EncodeDPCM(raw []byte, rateIdx int) (DPCMSample, error) {
	if rateIdx < 0 || rateIdx > 15 {
		return DPCMSample{}, fmt.Errorf("dpcm: rate index %d out of range 0..15", rateIdx)
	}
	active, err := extractActivePCM(raw)
	if err != nil {
		return DPCMSample{}, err
	}
	return encodeActiveDPCM(active, float64(sfxRefSR), rateIdx)
}

func extractActivePCM(raw []byte) ([]float64, error) {
	if len(raw) < 16 {
		return nil, errors.New("dpcm: sound resource too short")
	}
	pcm := make([]float64, len(raw)-8)
	peak := 0.0
	for i, b := range raw[8:] {
		v := float64(int8(b)) / 128.0
		pcm[i] = v
		if a := math.Abs(v); a > peak {
			peak = a
		}
	}
	if peak < 4.0/128.0 {
		return nil, errors.New("dpcm: sound resource is silent")
	}
	thr := max(2.0/128.0, peak*0.03)
	i0, i1 := 0, len(pcm)
	for i, v := range pcm {
		if math.Abs(v) >= thr {
			i0 = i
			break
		}
	}
	for i := len(pcm) - 1; i >= i0; i-- {
		if math.Abs(pcm[i]) >= thr {
			i1 = i + 1
			break
		}
	}
	i0 = max(0, i0-8)
	i1 = min(len(pcm), i1+16)
	active := make([]float64, i1-i0)
	copy(active, pcm[i0:i1])
	// Remove DC offset so delta modulation stays centered.
	mean := 0.0
	for _, v := range active {
		mean += v
	}
	mean /= float64(len(active))
	for i := range active {
		active[i] -= mean
	}
	return active, nil
}

// resampleSinc resamples src from srcHz to dstHz using a Hann-windowed sinc
// kernel (naturally anti-aliasing both upsampling and downsampling).
func resampleSinc(src []float64, srcHz, dstHz float64) []float64 {
	if len(src) == 0 {
		return nil
	}
	ratio := dstHz / srcHz
	outLen := max(1, int(math.Round(float64(len(src))*ratio)))
	out := make([]float64, outLen)
	const halfLobes = 4
	cutoff := 0.90
	if ratio < 1.0 {
		cutoff = 0.88 * ratio
	}
	support := float64(halfLobes)
	if ratio < 1.0 {
		support /= ratio
	}
	for i := 0; i < outLen; i++ {
		pos := float64(i) / ratio
		lo := max(0, int(math.Floor(pos-support)))
		hi := min(len(src)-1, int(math.Ceil(pos+support)))
		sum, wsum := 0.0, 0.0
		for j := lo; j <= hi; j++ {
			d := float64(j) - pos
			x := d * cutoff
			var sinc float64
			if math.Abs(x) < 1e-8 {
				sinc = 1.0
			} else {
				px := math.Pi * x
				sinc = math.Sin(px) / px
			}
			u := d / support
			if math.Abs(u) >= 1.0 {
				continue
			}
			win := 0.5 * (1.0 + math.Cos(math.Pi*u))
			w := sinc * win
			sum += src[j] * w
			wsum += w
		}
		if wsum > 0 {
			out[i] = sum / wsum
		}
	}
	return out
}

func encodeActiveDPCM(active []float64, srcHz float64, rateIdx int) (DPCMSample, error) {
	dstHz := DMCRateHz(rateIdx)
	resamp := resampleSinc(active, srcHz, dstHz)
	if len(resamp) == 0 {
		return DPCMSample{}, errors.New("dpcm: empty resampled buffer")
	}

	// Cap at the single-transfer 2A03 hardware limit (4081 bytes = 32648 bits),
	// reserving up to 64 bits for the return-to-center tail.
	maxBody := dmcMaxLen*8 - 64
	if len(resamp) > maxBody {
		resamp = resamp[:maxBody]
		fade := min(256, len(resamp))
		for i := 0; i < fade; i++ {
			resamp[len(resamp)-fade+i] *= 0.5 * (1.0 + math.Cos(math.Pi*float64(i)/float64(fade)))
		}
	}

	// Gentle 1-pole low-pass just under 5.2 kHz to suppress harsh aliasing /
	// slope-overload grit from sharp edges while keeping speech/explosion bite.
	lpCut := min(5200.0, 0.42*dstHz)
	alpha := 1.0 - math.Exp(-2.0*math.Pi*lpCut/dstHz)
	lp := 0.0
	for i, v := range resamp {
		lp += alpha * (v - lp)
		resamp[i] = lp
	}

	// Normalize peak gently around +/-50 DAC units (range ~14..114 on 0..127)
	// so every hero SFX is punchy without hitting DAC rail clipping.
	peak := 0.0
	for _, v := range resamp {
		if a := math.Abs(v); a > peak {
			peak = a
		}
	}
	if peak < 1e-6 {
		return DPCMSample{}, errors.New("dpcm: silent after resampling")
	}
	const targetPeak = 50.0
	gain := targetPeak / peak

	// Pad total byte count to 16*L + 1 <= 4081, adding a brief tail that walks
	// back cleanly toward dmcInitLevel ($40) to avoid DC pops.
	rawBytes := (len(resamp) + 7) / 8
	// Ensure room for at least 16 bits of settle when length allows.
	if len(resamp)+16 <= dmcMaxLen*8 {
		rawBytes = (len(resamp) + 16 + 7) / 8
	}
	lVal := 0
	if rawBytes > 1 {
		lVal = (rawBytes - 1 + dmcLenUnit - 1) / dmcLenUnit
	}
	if lVal > 255 {
		lVal = 255
	}
	byteLen := lVal*dmcLenUnit + 1
	totalBits := byteLen * 8

	out := make([]byte, byteLen)
	dac := dmcInitLevel
	for i := 0; i < totalBits; i++ {
		var target float64
		if i < len(resamp) {
			target = float64(dmcInitLevel) + resamp[i]*gain
			if target < 2 {
				target = 2
			} else if target > 125 {
				target = 125
			}
		} else {
			target = float64(dmcInitLevel)
		}
		if float64(dac) < target {
			if dac <= 125 {
				dac += 2
			}
			out[i>>3] |= 1 << uint(i&7)
		} else {
			if dac >= 2 {
				dac -= 2
			}
		}
	}

	return DPCMSample{
		RateIdx: rateIdx,
		Data:    out,
	}, nil
}

// DecodeDPCM reconstructs the 7-bit 2A03 DAC waveform (values 0..127) from an
// encoded DPCM byte slice, starting at dmcInitLevel ($40).
func DecodeDPCM(data []byte) []int {
	out := make([]int, len(data)*8)
	dac := dmcInitLevel
	for i := 0; i < len(out); i++ {
		if (data[i>>3]>>uint(i&7))&1 != 0 {
			if dac <= 125 {
				dac += 2
			}
		} else {
			if dac >= 2 {
				dac -= 2
			}
		}
		out[i] = dac
	}
	return out
}

// DPCMEntry is a placed DPCM sample ready to emit in DIR_DPCM.
type DPCMEntry struct {
	Res    int
	Name   string
	Bank   int
	Addr64 byte // offset inside 8 KB bank divided by 64 ($C000 + addr64*64)
	Len16  byte // (len(Data) - 1) / 16
	Rate   int
	Flags  byte
	Bytes  int
}

// DPCMBank is one 8 KB ROM bank packed with 64-byte-aligned DPCM samples.
type DPCMBank struct {
	Num  int
	Used int
	Buf  []byte
}

// PackDPCM packs samples into 8 KB banks starting at startBank, using at most
// maxBanks banks. Identical sample waveforms are deduplicated automatically;
// samples are placed largest-first at 64-byte-aligned offsets.
func PackDPCM(samples []DPCMSample, startBank, maxBanks int) (entries []DPCMEntry, banks []DPCMBank, skipped int) {
	if len(samples) == 0 || maxBanks <= 0 {
		return nil, nil, len(samples)
	}
	type uniqueBlob struct {
		hash    [32]byte
		data    []byte
		samples []DPCMSample
		bank    int
		addr64  byte
		placed  bool
	}
	byHash := map[[32]byte]*uniqueBlob{}
	var blobs []*uniqueBlob
	for _, s := range samples {
		if len(s.Data) == 0 || len(s.Data) > dmcMaxLen {
			skipped++
			continue
		}
		h := sha256.Sum256(s.Data)
		if b, ok := byHash[h]; ok {
			b.samples = append(b.samples, s)
			continue
		}
		b := &uniqueBlob{hash: h, data: s.Data, samples: []DPCMSample{s}}
		byHash[h] = b
		blobs = append(blobs, b)
	}
	// First-fit decreasing by aligned footprint.
	sort.Slice(blobs, func(i, j int) bool {
		if len(blobs[i].data) != len(blobs[j].data) {
			return len(blobs[i].data) > len(blobs[j].data)
		}
		return blobs[i].samples[0].Res < blobs[j].samples[0].Res
	})

	for _, b := range blobs {
		padded := ((len(b.data) + dmcAlign - 1) / dmcAlign) * dmcAlign
		placed := false
		for i := range banks {
			off := ((banks[i].Used + dmcAlign - 1) / dmcAlign) * dmcAlign
			if off+len(b.data) <= dmcBankSize {
				copy(banks[i].Buf[off:], b.data)
				banks[i].Used = min(dmcBankSize, off+padded)
				b.bank = banks[i].Num
				b.addr64 = byte(off / dmcAlign)
				b.placed = true
				placed = true
				break
			}
		}
		if !placed && len(banks) < maxBanks {
			buf := make([]byte, dmcBankSize)
			// Fill unused space with $55 (alternating 0/1 bits, quiet DC idle).
			for i := range buf {
				buf[i] = 0x55
			}
			copy(buf, b.data)
			bn := startBank + len(banks)
			banks = append(banks, DPCMBank{Num: bn, Used: min(dmcBankSize, padded), Buf: buf})
			b.bank = bn
			b.addr64 = 0
			b.placed = true
			placed = true
		}
		if !placed {
			skipped += len(b.samples)
			continue
		}
		for _, s := range b.samples {
			entries = append(entries, DPCMEntry{
				Res:    s.Res,
				Name:   s.Name,
				Bank:   b.bank,
				Addr64: b.addr64,
				Len16:  s.LenByte(),
				Rate:   s.RateIdx,
				Flags:  s.Flags,
				Bytes:  len(s.Data),
			})
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Res < entries[j].Res })
	return entries, banks, skipped
}

// BuildDPCMTable encodes the DIR_DPCM lookup table:
// 5 bytes per entry (res, bank, addr64, len16, rate_flags), terminated by $FF.
func BuildDPCMTable(entries []DPCMEntry) []byte {
	tab := make([]byte, 0, len(entries)*5+1)
	for _, e := range entries {
		tab = append(tab,
			byte(e.Res),
			byte(e.Bank),
			e.Addr64,
			e.Len16,
			byte(e.Rate&0x0F)|(e.Flags&0xF0),
		)
	}
	tab = append(tab, 0xFF)
	return tab
}
