package nesconvert

import (
	_ "embed"
	"fmt"
	"path/filepath"
	"strings"
)

//go:embed awdemo.json
var embeddedDemoConfig []byte

//go:embed awfull.json
var embeddedFullConfig []byte

// PresetConfig returns a built-in config ("demo" or "full", or matching
// awdemo.json / awfull.json filename) parsed with dir set to "config" so
// relative "strings": "strings.json" resolves to config/strings.json.
func PresetConfig(name string) (*Config, bool, error) {
	var raw []byte
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "demo", "awdemo.json":
		raw = embeddedDemoConfig
	case "full", "awfull.json":
		raw = embeddedFullConfig
	default:
		base := strings.ToLower(filepath.Base(name))
		switch base {
		case "awdemo.json":
			raw = embeddedDemoConfig
		case "awfull.json":
			raw = embeddedFullConfig
		default:
			return nil, false, nil
		}
	}
	cfg, err := ParseConfig(raw, "config")
	if err != nil {
		return nil, true, fmt.Errorf("embedded config %q: %w", name, err)
	}
	return cfg, true, nil
}
