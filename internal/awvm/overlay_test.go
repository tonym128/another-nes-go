package awvm

import (
	"reflect"
	"testing"
)

// picture: a copy of the backdrop, these draws on it, and a flip.
func picture(t *ovTrack, dy int, draws ...int) {
	t.copied(KeptPage, 1, 16001, dy)
	for _, pc := range draws {
		t.draw(1, pc, true)
	}
	t.shown(1)
}

func TestOverlays(t *testing.T) {
	tr := newOvTrack()
	tr.draw(KeptPage, 100, true)
	picture(tr, 0, 10, 20, 30)
	picture(tr, 0, 10, 30) // 20 is not in every picture
	tr.draw(KeptPage, 200, true)
	picture(tr, 0, 30, 40) // 30 is over this backdrop too
	tr.draw(KeptPage, 300, true)
	picture(tr, 8, 50) // shaken: it would move with the backdrop
	tr.fill(KeptPage, 400)
	picture(tr, 0, 60) // no draw to put it with
	o := tr.solve()
	want := map[int][]int{100: {10, 30}, 200: {30, 40}}
	if !reflect.DeepEqual(o.In[16001], want) {
		t.Errorf("got %v, want %v", o.In[16001], want)
	}

	// drawn over the same backdrop another time without it: not an overlay
	tr.draw(KeptPage, 100, true)
	picture(tr, 0, 30)
	if o = tr.solve(); !reflect.DeepEqual(o.In[16001][100], []int{30}) {
		t.Errorf("got %v, want only 30 over 100", o.In[16001][100])
	}
}
