package awvm

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

func TestWalkerInputMapping(t *testing.T) {
	cases := []struct {
		mask     int
		lr, ud   int32
		pos, act int32
		action   int32
	}{
		{0x00, 0, 0, 0, 0, 0},
		{0x01, 1, 0, 1, 1, 0},     // right
		{0x02, -1, 0, 2, 2, 0},    // left
		{0x04, 0, 1, 4, 4, 0},     // down
		{0x08, 0, -1, 8, 8, 0},    // up / jump
		{0x80, 0, 0, 0, 0x80, 1},  // action
		{0x81, 1, 0, 1, 0x81, 1},  // sprint right
		{0x89, 1, -1, 9, 0x89, 1}, // jump right + action
		{0x86, -1, 1, 6, 0x86, 1}, // crouch left + action
	}
	for _, tc := range cases {
		var vars [256]int32
		walkerInput(&vars, tc.mask)
		if vars[varLeftright] != tc.lr {
			t.Errorf("mask=0x%02X: leftright=%d want %d", tc.mask, vars[varLeftright], tc.lr)
		}
		if vars[varJumpdown] != tc.ud || vars[varUpdown] != tc.ud {
			t.Errorf("mask=0x%02X: jumpdown=%d updown=%d want %d", tc.mask, vars[varJumpdown], vars[varUpdown], tc.ud)
		}
		if vars[varPosmask] != tc.pos || vars[varActmask] != tc.act || vars[varAction] != tc.action {
			t.Errorf("mask=0x%02X: pos=%d act=%d action=%d want %d,%d,%d",
				tc.mask, vars[varPosmask], vars[varActmask], vars[varAction], tc.pos, tc.act, tc.action)
		}
	}
}

func TestVMCloneIndependence(t *testing.T) {
	prof := NewProfile()
	vm := New(nil, nil, nil, prof, nil, nil)
	vm.Vars[0x67] = 42
	vm.Pages[0][10] = 7
	vm.Tags[1][20] = 3
	vm.PC[5] = 0x1234

	cp := vm.clone()
	cp.Vars[0x67] = 99
	cp.Pages[0][10] = 15
	cp.Tags[1][20] = 9
	cp.PC[5] = 0x5678

	if vm.Vars[0x67] != 42 {
		t.Fatalf("source Vars mutated: got %d", vm.Vars[0x67])
	}
	if vm.Pages[0][10] != 7 {
		t.Fatalf("source Pages mutated: got %d", vm.Pages[0][10])
	}
	if vm.Tags[1][20] != 3 {
		t.Fatalf("source Tags mutated: got %d", vm.Tags[1][20])
	}
	if vm.PC[5] != 0x1234 {
		t.Fatalf("source PC mutated: got 0x%X", vm.PC[5])
	}
	if cp.Prof != prof {
		t.Fatalf("clone should share target Profile")
	}
}

func TestRunWalkersSkipsMissingParts(t *testing.T) {
	prof := NewProfile()
	cfg := ProfileCfg{
		Parts: map[int]awbase.PartRes{
			16001: {PID: 16001},
			16002: {PID: 16002},
		},
		ProfileWalkers: true,
	}
	res, err := RunWalkers(nil, cfg, prof, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res != nil {
		t.Fatalf("expected nil result when no 16003-16006 parts present, got %+v", res)
	}
}

func makeSyntheticData(t *testing.T, code []byte) (*awbase.Data, map[int]awbase.PartRes) {
	t.Helper()
	dir := t.TempDir()
	pal := make([]byte, 32*32)
	// Palette 3: non-black entries for colours 1 and 2
	pal[3*32+1*2] = 0x0F
	pal[3*32+1*2+1] = 0x00
	pal[3*32+2*2] = 0x00
	pal[3*32+2*2+1] = 0xF0
	poly := []byte{0}

	blobs := [][]byte{pal, code, poly}
	types := []byte{awbase.RTPalette, awbase.RTBytecode, 5}
	var bank []byte
	var memlist []byte
	for i, b := range blobs {
		off := uint32(len(bank))
		bank = append(bank, b...)
		var ent [20]byte
		ent[0] = 0
		ent[1] = types[i]
		ent[7] = 1 // BANK01
		binary.BigEndian.PutUint32(ent[8:12], off)
		binary.BigEndian.PutUint32(ent[12:16], uint32(len(b)))
		binary.BigEndian.PutUint32(ent[16:20], uint32(len(b)))
		memlist = append(memlist, ent[:]...)
	}
	var end [20]byte
	end[0] = 0xFF
	memlist = append(memlist, end[:]...)

	if err := os.WriteFile(filepath.Join(dir, "MEMLIST.BIN"), memlist, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "BANK01"), bank, 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := awbase.OpenData(dir)
	if err != nil {
		t.Fatal(err)
	}
	parts := map[int]awbase.PartRes{
		PartTank: {PID: PartTank, Pal: 0, Code: 1, Poly: 2},
	}
	return d, parts
}

func TestRunWalkersSyntheticAndDeterministic(t *testing.T) {
	// Tiny bytecode for Part 16005: SETPAL 3, FILL page 1 c=2, DISP 1, YIELD, KILL.
	code := []byte{
		0x0B, 0x03, 0x00, // SETPAL 3
		0x0E, 0x01, 0x02, // FILL page 1, colour 2
		0x10, 0x01, // DISP page 1
		0x06, // YIELD
		0x11, // KILL
	}
	data, parts := makeSyntheticData(t, code)
	cfg := ProfileCfg{
		Parts:          parts,
		FirstPart:      PartTank,
		ProfileWalkers: true,
	}

	prof1 := NewProfile()
	res1, err := RunWalkers(data, cfg, prof1, nil, nil)
	if err != nil {
		t.Fatalf("RunWalkers #1: %v", err)
	}
	if res1 == nil || res1.LivePals != 1 || res1.TotalPals != 1 {
		t.Fatalf("unexpected res1: %+v", res1)
	}
	if res1.AddedPals != 1 {
		t.Fatalf("expected AddedPals=1, got %d", res1.AddedPals)
	}
	if got := formatPartCoverage(res1); got != "16005:1/1" {
		t.Fatalf("formatPartCoverage = %q, want %q", got, "16005:1/1")
	}

	prof2 := NewProfile()
	res2, err := RunWalkers(data, cfg, prof2, nil, nil)
	if err != nil {
		t.Fatalf("RunWalkers #2: %v", err)
	}
	if res1.Frames != res2.Frames || res1.LivePals != res2.LivePals {
		t.Fatalf("non-deterministic walker run: %+v vs %+v", res1, res2)
	}
	st1, ok1 := prof1.Pals.Get(PartPal{Part: PartTank, Pal: 3})
	st2, ok2 := prof2.Pals.Get(PartPal{Part: PartTank, Pal: 3})
	if !ok1 || !ok2 || st1.Frames != st2.Frames || st1.Pix != st2.Pix {
		t.Fatalf("profile stats differ between runs")
	}
}

func TestHasInteractiveWalker(t *testing.T) {
	for _, pid := range []int{16003, 16004, 16005, 16006} {
		if !HasInteractiveWalker(pid) {
			t.Errorf("expected HasInteractiveWalker(%d) == true", pid)
		}
	}
	for _, pid := range []int{16001, 16002, 16007, 16008, 16009} {
		if HasInteractiveWalker(pid) {
			t.Errorf("expected HasInteractiveWalker(%d) == false", pid)
		}
	}
}
