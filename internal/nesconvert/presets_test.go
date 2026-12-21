package nesconvert

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestEmbeddedConfigsMatchRepo(t *testing.T) {
	cases := []struct {
		name     string
		embedded []byte
		relPath  string
	}{
		{"demo", embeddedDemoConfig, filepath.Join("..", "..", "config", "awdemo.json")},
		{"full", embeddedFullConfig, filepath.Join("..", "..", "config", "awfull.json")},
	}
	for _, tc := range cases {
		disk, err := os.ReadFile(tc.relPath)
		if err != nil {
			t.Fatalf("read %s: %v", tc.relPath, err)
		}
		if !bytes.Equal(tc.embedded, disk) {
			t.Fatalf("embedded %s config differs from %s", tc.name, tc.relPath)
		}
		cfg, ok, err := PresetConfig(tc.name)
		if err != nil || !ok {
			t.Fatalf("PresetConfig(%q): ok=%v err=%v", tc.name, ok, err)
		}
		if !cfg.HasFirstPart || cfg.FirstPart != 16001 {
			t.Fatalf("PresetConfig(%q) first_part=%d", tc.name, cfg.FirstPart)
		}
		if cfg.StringsPath != "strings.json" || cfg.Dir != "config" {
			t.Fatalf("PresetConfig(%q) strings=%q dir=%q", tc.name, cfg.StringsPath, cfg.Dir)
		}
		if !cfg.ProfileWalkers {
			t.Fatalf("PresetConfig(%q) ProfileWalkers=false, want true", tc.name)
		}
	}
}

func TestParseConfigProfileWalkersToggle(t *testing.T) {
	cDefault, err := ParseConfig([]byte(`{"first_part": 16001}`), "")
	if err != nil {
		t.Fatal(err)
	}
	if !cDefault.ProfileWalkers {
		t.Fatalf("default ProfileWalkers=false, want true")
	}
	cFalse, err := ParseConfig([]byte(`{"profile_walkers": false}`), "")
	if err != nil {
		t.Fatal(err)
	}
	if cFalse.ProfileWalkers {
		t.Fatalf("explicit false ProfileWalkers=true, want false")
	}
	cTrue, err := ParseConfig([]byte(`{"profile_walkers": true}`), "")
	if err != nil {
		t.Fatal(err)
	}
	if !cTrue.ProfileWalkers {
		t.Fatalf("explicit true ProfileWalkers=false, want true")
	}
}
