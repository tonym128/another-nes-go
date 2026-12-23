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

// What was fixed in the converter for Another World is in its presets now.
func TestGameOptions(t *testing.T) {
	full, _, err := PresetConfig("full")
	if err != nil {
		t.Fatal(err)
	}
	if full.MaxDrops != 2 || full.SelectPart != 16008 || !full.SoundPatches || full.Colours == nil || len(full.Colours.Coloured) != 1 || full.Colours.Merge != 65 {
		t.Errorf("full preset: %+v, colours %+v", full, full.Colours)
	}
	own, err := ParseConfig([]byte(`{"max_drops": 5}`), "")
	if err != nil {
		t.Fatal(err)
	}
	if own.MaxDrops != 5 || own.SelectPart != 0 || own.SoundPatches {
		t.Errorf("another game: %+v", own)
	}
	if own, err = ParseConfig([]byte(`{"sound_patches": "sounds.json"}`), "/game"); err != nil || own.PatchFile != "/game/sounds.json" || own.SoundPatches {
		t.Errorf("a patch file: %+v, %v", own, err)
	}
	if _, err := ParseConfig([]byte(`{"max_drops": 256}`), ""); err == nil {
		t.Error("max_drops 256 accepted")
	}
}
