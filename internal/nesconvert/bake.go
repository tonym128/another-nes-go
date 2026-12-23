package nesconvert

import (
	"fmt"

	"github.com/tonym128/another-nes-go/internal/awbase"
	"github.com/tonym128/another-nes-go/internal/awvm"
	"github.com/tonym128/another-nes-go/internal/bake"
)

// bakeShapes replaces polygon decoding by baked scanlines for as many shapes
// as the banks still free hold, changing the bytecode and polygon data
// already placed in rom.
func bakeShapes(rom *Rom, data *awbase.Data, present map[int]awbase.PartRes, merge, exact bool, prof *awvm.Profile,
	log func(string, ...any)) error {
	type blob struct {
		first int
		data  []byte
	}
	blobs := map[int]*blob{}
	get := func(res int, whole bool) (*blob, error) {
		if b, ok := blobs[res]; ok {
			return b, nil
		}
		raw, err := data.Load(res)
		if err != nil {
			return nil, err
		}
		first := rom.Place(fmt.Sprintf("res:%d", res), raw)
		n := len(raw)
		if whole { // polygon data: links may go in the last bank's padding too
			n = min((n+awbase.Bank-1)/awbase.Bank*awbase.Bank, 0x10000)
		}
		b := &blob{first: first}
		for i := 0; i < n; i += awbase.Bank {
			b.data = append(b.data, rom.Banks[first+i/awbase.Bank][:min(awbase.Bank, n-i)]...)
		}
		blobs[res] = b
		return b, nil
	}
	segs := map[int]*bake.Segment{}
	seg := func(res int) (*bake.Segment, error) {
		if s, ok := segs[res]; ok {
			return s, nil
		}
		b, err := get(res, true)
		if err != nil {
			return nil, err
		}
		segs[res] = &bake.Segment{Data: b.data, Bank: b.first, Draws: map[int]int{}}
		if prof != nil {
			for k, n := range prof.Draws {
				if k.Res == res {
					segs[res].Draws[k.Off] = n
				}
			}
		}
		return segs[res], nil
	}
	var parts []*bake.Part
	done := map[int]awbase.PartRes{} // parts can share all their resources
	for _, pr := range sortedPartRes(present) {
		if d, ok := done[pr.Code]; ok {
			if d.Poly != pr.Poly || d.Poly2 != pr.Poly2 {
				return fmt.Errorf("parts %d and %d share bytecode but not polygons: cannot bake", d.PID, pr.PID)
			}
			continue
		}
		done[pr.Code] = pr
		c, err := get(pr.Code, false)
		if err != nil {
			return err
		}
		p := &bake.Part{PID: pr.PID, Code: c.data}
		if p.Poly, err = seg(pr.Poly); err != nil {
			return err
		}
		if pr.Poly2 != 0 {
			if p.Poly2, err = seg(pr.Poly2); err != nil {
				return err
			}
		}
		parts = append(parts, p)
	}
	var overlays *awvm.Overlays
	if prof != nil && merge {
		overlays = prof.Overlays
	}
	res, err := bake.Link(parts, bake.Options{FirstBank: rom.Next, MaxBanks: 127 - rom.Next, Merge: merge, Exact: exact, Overlays: overlays})
	if err != nil {
		return err
	}
	for _, b := range blobs {
		for i := 0; i < len(b.data); i += awbase.Bank {
			copy(rom.Banks[b.first+i/awbase.Bank], b.data[i:min(i+awbase.Bank, len(b.data))])
		}
	}
	for _, b := range res.Banks {
		rom.Banks[rom.Next] = b
		rom.Next++
	}
	log("  %s", res)
	return nil
}
