package sfx

import (
	"bytes"
	"strings"
	"testing"
)

// Another World's own patches, written as a file: the same bytes.
func TestParsePatches(t *testing.T) {
	got, err := ParsePatches([]byte(`{
		"0x31": {"script": [["triangle", 17, 7, -22], ["wait", 8], ["triangle", 20, 7, -20], ["wait", 8], ["triangle", 25, 10, -18]]},
		"8": {"layered": true, "script": [["noise", 10, 95, 3, -1, 0, 0, 1]]},
		"13": {"note": 20, "layered": true, "script": [["triangle", 30, 6, 56], ["noise", 6, 7, 12, -28, 14, 0, 1]]},
		"1": {"script": [["pulse", 27, 14, 10, -4, 5, 2, 0], ["noise_slide", 0, -2], ["noise_slide", -3, 2, 13, 0], ["pulse_slide", 0, -14], ["noise_volume", 7, -4], ["pulse_volume", 5, 1], ["triangle_slide", -14]]}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	for res, want := range map[int]Patch{
		0x31: {0x80, patches[0x31].script},
		8:    {0xC0, patches[8].script},
		13:   {0xC0, patches[13].script},
		1:    {0x80, hexBytes("82 3b 0e 05 b1 0a fc 83 ff ff 00 fe 83 00 d0 fd 02 85 00 f2 86 07 fc 87 05 01 84 f2 00")},
	} {
		if got[res].Mode != want.Mode || !bytes.Equal(got[res].Script, want.Script) {
			t.Errorf("sound %d: got %x % x, want %x % x", res, got[res].Mode, got[res].Script, want.Mode, want.Script)
		}
	}
	for bad, says := range map[string]string{
		`{"1": {"script": [["bang", 1]]}}`:                                   `no "bang"`,
		`{"1": {"script": [["noise", 16, 1, 1, 1]]}}`:                        "period is 16",
		`{"1": {"script": [["noise", 1, 1]]}}`:                               "4 to 7 numbers",
		`{"1": {"layered": true, "script": [["wait", 1]]}}`:                  "cannot wait",
		`{"1": {"script": [["triangle", -100, 1, 0]]}}`:                      "out of reach",
		`{"1": {"script": []}}`:                                              "no script",
		`{"1": {"script": [["wait", 1]]}, "0x1": {"script": [["wait", 1]]}}`: "twice",
	} {
		if _, err := ParsePatches([]byte(bad)); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: got %v, want %q", bad, err, says)
		}
	}
}
