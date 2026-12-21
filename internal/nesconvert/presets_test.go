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
	}
}
