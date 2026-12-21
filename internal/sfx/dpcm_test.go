package sfx

import (
	"bytes"
	"math"
	"testing"
)

func makePCMResource(pcm []int8) []byte {
	raw := make([]byte, 8+len(pcm))
	words := len(pcm) / 2
	raw[0] = byte(words >> 8)
	raw[1] = byte(words)
	for i, s := range pcm {
		raw[8+i] = byte(s)
	}
	return raw
}

func TestEncodeDPCMSineSNRAndFormat(t *testing.T) {
	// 180 Hz sine wave at AW ref rate (10559 Hz) for ~0.25s.
	n := sfxRefSR / 4
	pcm := make([]int8, n)
	for i := range pcm {
		v := 96.0 * math.Sin(2*math.Pi*180.0*float64(i)/float64(sfxRefSR))
		pcm[i] = int8(math.Round(v))
	}
	raw := makePCMResource(pcm)

	smp, err := EncodeDPCM(raw, 0x0D) // 21.3 kHz
	if err != nil {
		t.Fatalf("EncodeDPCM: %v", err)
	}
	if len(smp.Data) == 0 || len(smp.Data) > dmcMaxLen {
		t.Fatalf("invalid DPCM length %d (max %d)", len(smp.Data), dmcMaxLen)
	}
	if (len(smp.Data)-1)%16 != 0 {
		t.Fatalf("DPCM length %d is not 16*L + 1", len(smp.Data))
	}
	if int(smp.LenByte())*16+1 != len(smp.Data) {
		t.Fatalf("LenByte mismatch: lenByte=%d len=%d", smp.LenByte(), len(smp.Data))
	}

	dec := DecodeDPCM(smp.Data)
	dstHz := DMCRateHz(0x0D)
	// Compare active body (excluding the trailing return-to-center pad) against
	// best-scaled original sine to measure reconstruction SNR.
	body := min(len(dec), int(0.22*dstHz))
	var sigPow, errPow float64
	// Compute optimal scale factor to align normalized amplitude with input.
	var dot, rr float64
	for i := 0; i < body; i++ {
		ref := math.Sin(2 * math.Pi * 180.0 * float64(i) / dstHz)
		y := float64(dec[i] - dmcInitLevel)
		dot += y * ref
		rr += ref * ref
	}
	scale := dot / rr
	for i := 0; i < body; i++ {
		ref := scale * math.Sin(2*math.Pi*180.0*float64(i)/dstHz)
		y := float64(dec[i] - dmcInitLevel)
		sigPow += ref * ref
		d := y - ref
		errPow += d * d
	}
	snrDB := 10 * math.Log10(sigPow/errPow)
	if snrDB < 12.0 {
		t.Fatalf("expected SNR >= 12 dB for 180 Hz sine @ 21.3 kHz, got %.2f dB", snrDB)
	}
	// End of padded sample should settle cleanly near center (64).
	end := dec[len(dec)-1]
	if abs(end-dmcInitLevel) > 4 {
		t.Fatalf("expected sample tail near %d, got %d", dmcInitLevel, end)
	}
}

func TestEncodeDPCMSilenceRejected(t *testing.T) {
	raw := makePCMResource(make([]int8, 1024))
	if _, err := EncodeDPCM(raw, 0x0C); err == nil {
		t.Fatal("expected error for silent sample")
	}
	if _, err := EncodeDPCM([]byte{0, 1, 2}, 0x0C); err == nil {
		t.Fatal("expected error for truncated sample")
	}
	if _, ok := LookupHeroDPCM(0x0A, raw); ok {
		t.Fatal("LookupHeroDPCM should reject silent sample")
	}
}

func TestEncodeDPCMClampsLongSample(t *testing.T) {
	// 3.5 seconds at 10.5 kHz exceeds single DMC transfer at rate $0C.
	n := sfxRefSR * 7 / 2
	pcm := make([]int8, n)
	for i := range pcm {
		pcm[i] = int8(60.0 * math.Sin(2*math.Pi*120.0*float64(i)/float64(sfxRefSR)))
	}
	raw := makePCMResource(pcm)
	smp, err := EncodeDPCM(raw, 0x0C)
	if err != nil {
		t.Fatalf("EncodeDPCM: %v", err)
	}
	if len(smp.Data) != dmcMaxLen {
		t.Fatalf("expected clamped length %d, got %d", dmcMaxLen, len(smp.Data))
	}
	if smp.LenByte() != 255 {
		t.Fatalf("expected LenByte 255, got %d", smp.LenByte())
	}
}

func TestPackDPCMAlignmentDedupAndTable(t *testing.T) {
	a := bytes.Repeat([]byte{0xAA}, 3201) // 200*16 + 1
	b := bytes.Repeat([]byte{0x33}, 1601) // 100*16 + 1
	c := bytes.Repeat([]byte{0x33}, 1601) // duplicate of b
	d := bytes.Repeat([]byte{0xCC}, 4081) // max size

	samples := []DPCMSample{
		{Res: 0x09, Name: "A", RateIdx: 0x0C, Flags: DPCMLayerSynth, Data: a},
		{Res: 0x4B, Name: "B", RateIdx: 0x0D, Flags: DPCMLayerSynth, Data: b},
		{Res: 0x6C, Name: "C", RateIdx: 0x0D, Flags: DPCMLayerSynth, Data: c},
		{Res: 0x8C, Name: "D", RateIdx: 0x0B, Flags: DPCMLayerSynth, Data: d},
	}

	entries, banks, skipped := PackDPCM(samples, 90, 4)
	if skipped != 0 {
		t.Fatalf("unexpected skipped=%d", skipped)
	}
	if len(entries) != 4 {
		t.Fatalf("expected 4 entries, got %d", len(entries))
	}
	if len(banks) != 2 {
		t.Fatalf("expected 2 packed banks (D+A in bank 90, B in bank 91), got %d", len(banks))
	}
	byRes := map[int]DPCMEntry{}
	for _, e := range entries {
		byRes[e.Res] = e
		if int(e.Addr64)*64+e.Bytes > dmcBankSize {
			t.Fatalf("entry 0x%02X overflows 8 KB bank", e.Res)
		}
		if e.Bank < 90 || e.Bank >= 90+len(banks) {
			t.Fatalf("entry 0x%02X invalid bank %d", e.Res, e.Bank)
		}
	}
	if byRes[0x4B].Bank != byRes[0x6C].Bank || byRes[0x4B].Addr64 != byRes[0x6C].Addr64 {
		t.Fatalf("expected duplicate waveforms 0x4B and 0x6C to share storage: %+v vs %+v", byRes[0x4B], byRes[0x6C])
	}
	tab := BuildDPCMTable(entries)
	if len(tab) != 4*5+1 || tab[len(tab)-1] != 0xFF {
		t.Fatalf("bad table layout: len=%d last=0x%02X", len(tab), tab[len(tab)-1])
	}
	// Verify headroom cap skips gracefully.
	entries2, banks2, skipped2 := PackDPCM(samples, 90, 1)
	if len(banks2) != 1 || skipped2 == 0 || len(entries2) >= len(entries) {
		t.Fatalf("expected bank cap to skip excess samples: entries=%d banks=%d skipped=%d", len(entries2), len(banks2), skipped2)
	}
}
