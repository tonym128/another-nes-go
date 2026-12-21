package fetch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseStringTableBothEndians(t *testing.T) {
	// Big-endian (Amiga) table:
	//   0x0001 "P E A N U T" 0 0 (len 11, +2=13 -> pad 1 -> 14)
	//   0x0002 "A\rB" 0 0 (len 3, +2=5 -> pad 1 -> 6)
	//   0x013C "CODE" 0 0 (len 4, +2=6 -> even -> 6)
	//   0xFFFF
	be := []byte{
		0xDE, 0xAD,
		0x00, 0x01, 'P', ' ', 'E', ' ', 'A', ' ', 'N', ' ', 'U', ' ', 'T', 0, 0, 0,
		0x00, 0x02, 'A', '\r', 'B', 0, 0, 0,
		0x01, 0x3C, 'C', 'O', 'D', 'E', 0, 0,
		0xFF, 0xFF,
	}
	got, err := ParseStringTable(be, true)
	if err != nil {
		t.Fatalf("ParseStringTable(BE): %v", err)
	}
	if got[1] != "P E A N U T" || got[2] != "A\nB" || got[0x13C] != "CODE" || len(got) != 3 {
		t.Fatalf("unexpected BE strings: %#v", got)
	}

	// Little-endian (DOS) table
	le := []byte{
		0x01, 0x00, 'P', ' ', 'E', ' ', 'A', ' ', 'N', ' ', 'U', ' ', 'T', 0, 0, 0,
		0xF4, 0x01, 'H', 'i', 0, 0,
		0xFF, 0xFF,
	}
	gotLE, err := ParseStringTable(le, false)
	if err != nil {
		t.Fatalf("ParseStringTable(LE): %v", err)
	}
	if gotLE[1] != "P E A N U T" || gotLE[0x1F4] != "Hi" || len(gotLE) != 2 {
		t.Fatalf("unexpected LE strings: %#v", gotLE)
	}
}

func TestWriteStringsJSONMergeAndFormat(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config", "strings.json")
	nExt, nTot, err := WriteStringsJSON(p, map[int]string{
		0x1F4: "Demo <card> & more",
		0x001: "P E A N U T",
	}, true)
	if err != nil {
		t.Fatalf("first write: %v", err)
	}
	if nExt != 2 || nTot != 2 {
		t.Fatalf("got (%d, %d), want (2, 2)", nExt, nTot)
	}

	// Merge second set
	nExt, nTot, err = WriteStringsJSON(p, map[int]string{
		0x001: "P E A N U T  3000",
		0x15E: "EDJI",
	}, true)
	if err != nil {
		t.Fatalf("merge write: %v", err)
	}
	if nExt != 2 || nTot != 3 {
		t.Fatalf("got (%d, %d), want (2, 3)", nExt, nTot)
	}

	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n \"0x001\": \"P E A N U T  3000\",\n \"0x15E\": \"EDJI\",\n \"0x1F4\": \"Demo <card> & more\"\n}\n"
	if string(raw) != want {
		t.Fatalf("JSON mismatch:\ngot:\n%s\nwant:\n%s", string(raw), want)
	}
}

func TestParseVDFAndManifest(t *testing.T) {
	vdf := `"libraryfolders"
{
	"0"
	{
		"path"		"/home/user/.local/share/Steam"
		"apps"
		{
			"233550"		"0"
		}
	}
}`
	dirs := parseLibraryVDF(vdf)
	if len(dirs) != 1 || dirs[0] != filepath.Join("/home/user/.local/share/Steam", "steamapps") {
		t.Fatalf("parseLibraryVDF got %v", dirs)
	}

	acf := `"AppState"
{
	"appid"		"233550"
	"installdir"		"Another World"
}`
	if d := parseManifestInstallDir(acf); d != "Another World" {
		t.Fatalf("parseManifestInstallDir got %q", d)
	}
}
