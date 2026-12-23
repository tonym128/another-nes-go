// awnes converts Another World VM data files into an NES ROM (the Go port of
// tools/awnes.py).
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tonym128/another-nes-go/internal/awbase"
	"github.com/tonym128/another-nes-go/internal/buildruntime"
	"github.com/tonym128/another-nes-go/internal/fetch"
	"github.com/tonym128/another-nes-go/internal/nesconvert"
	"github.com/tonym128/another-nes-go/internal/nesruntime"
)

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "awnes:", err.Error())
	os.Exit(1)
}

// logf mirrors Python's print(): a line to stdout.
func logf(format string, args ...any) {
	fmt.Printf(format+"\n", args...)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: awnes <convert|info|buildruntime|fetch-demo|fetch-full> ...")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "convert":
		err = cmdConvert(os.Args[2:])
	case "info":
		err = cmdInfo(os.Args[2:])
	case "buildruntime":
		err = cmdBuildRuntime(os.Args[2:])
	case "fetch-demo":
		err = cmdFetchDemo(os.Args[2:])
	case "fetch-full":
		err = cmdFetchFull(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "awnes: unknown command %q\n", os.Args[1])
		os.Exit(2)
	}
	if err != nil {
		fatal(err)
	}
}

// argParser: the flags awnes takes, parsed by hand so positional arguments
// may appear anywhere (Python's argparse accepts them anywhere too).
type argParser struct {
	pos     []string
	out     string
	config  string
	runtime string
	report  string
	strings string
	hasStr  bool
	bake    string
}

func (p *argParser) parse(args []string) error {
	for i := 0; i < len(args); i++ {
		a := args[i]
		val := func() (string, error) {
			if j := strings.Index(a, "="); j >= 0 {
				return a[j+1:], nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("flag needs an argument: %s", a)
			}
			i++
			return args[i], nil
		}
		switch {
		case a == "-o" || a == "--out" || strings.HasPrefix(a, "-o=") || strings.HasPrefix(a, "--out="):
			v, err := val()
			if err != nil {
				return err
			}
			p.out = v
		case a == "--config" || strings.HasPrefix(a, "--config="):
			v, err := val()
			if err != nil {
				return err
			}
			p.config = v
		case a == "--runtime" || strings.HasPrefix(a, "--runtime="):
			v, err := val()
			if err != nil {
				return err
			}
			p.runtime = v
		case a == "--report" || strings.HasPrefix(a, "--report="):
			v, err := val()
			if err != nil {
				return err
			}
			p.report = v
		case a == "--strings" || strings.HasPrefix(a, "--strings="):
			v, err := val()
			if err != nil {
				return err
			}
			p.strings = v
			p.hasStr = true
		case a == "--bake" || strings.HasPrefix(a, "--bake="):
			v, err := val()
			if err != nil {
				return err
			}
			p.bake = v
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unrecognised argument %q", a)
		default:
			p.pos = append(p.pos, a)
		}
	}
	return nil
}

func cmdConvert(args []string) error {
	var err error
	var ap argParser
	if err := ap.parse(args); err != nil {
		return err
	}
	out, configPath, runtimeDir, reportPath := ap.out, ap.config, ap.runtime, ap.report
	if out == "" {
		return fmt.Errorf("the -o/--out argument is required")
	}
	if len(ap.pos) < 1 {
		return fmt.Errorf("a data directory is required")
	}
	dataDir := ap.pos[0]

	// config: file on disk, or built-in preset ("demo" / "full" / awdemo.json / awfull.json)
	cfg := &nesconvert.Config{MaxDrops: 2, SoundPatches: true}
	if configPath != "" {
		if raw, err := os.ReadFile(configPath); err == nil {
			abs, err := filepath.Abs(configPath)
			if err != nil {
				return err
			}
			cfg, err = nesconvert.ParseConfig(raw, filepath.Dir(abs))
			if err != nil {
				return err
			}
		} else if os.IsNotExist(err) {
			pCfg, ok, pErr := nesconvert.PresetConfig(configPath)
			if pErr != nil {
				return pErr
			}
			if !ok {
				return err
			}
			cfg = pCfg
		} else {
			return err
		}
	}
	if ap.hasStr {
		cfg.StringsPath = ap.strings
		cfg.Dir = ""
	}

	// --bake: how much drawing to do at conversion time (docs/perf-baked-shapes.md)
	switch ap.bake {
	case "", "off":
		cfg.Bake, cfg.BakeMerge, cfg.BakeExact = false, false, false
	case "all":
		cfg.Bake, cfg.BakeMerge = true, true
	case "shapes":
		cfg.Bake = true
	case "exact":
		cfg.Bake, cfg.BakeMerge, cfg.BakeExact = true, true, true
	default:
		return fmt.Errorf("--bake is off (the default), exact, shapes or all, not %q", ap.bake)
	}

	// runtime: the embedded banks, or --runtime DIR
	var rt nesruntime.Runtime
	if runtimeDir != "" {
		if _, serr := os.Stat(filepath.Join(runtimeDir, "fixed.bin")); serr != nil {
			return fmt.Errorf("runtime not built: run tools/build_runtime.py first")
		}
		rt, err = nesruntime.Load(runtimeDir)
		if err != nil {
			return err
		}
	} else {
		rt, err = nesruntime.Embedded()
		if err != nil {
			return err
		}
	}

	rep, err := nesconvert.Convert(dataDir, out, cfg, rt, logf)
	if err != nil {
		return err
	}
	if reportPath != "" {
		if err := os.WriteFile(reportPath, rep.JSON(), 0o644); err != nil {
			return err
		}
	}
	logf("wrote %s", out)
	return nil
}

func cmdInfo(args []string) error {
	var ap argParser
	if err := ap.parse(args); err != nil {
		return err
	}
	if len(ap.pos) < 1 {
		return fmt.Errorf("a data directory is required")
	}
	entries, err := awbase.ReadMemlist(ap.pos[0])
	if err != nil {
		return err
	}
	for _, e := range entries {
		logf("0x%02X type %d bank %02X packed %6d size %6d", e.Num, e.Type, e.Bank, e.Packed, e.Size)
	}
	return nil
}

// cmdBuildRuntime regenerates the runtime's tables and assembles it with
// ca65/ld65: awnes buildruntime [--window-row N] [--root DIR].
func cmdBuildRuntime(args []string) error {
	opts := buildruntime.Options{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		val := func() (string, error) {
			if j := strings.Index(a, "="); j >= 0 {
				return a[j+1:], nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("flag needs an argument: %s", a)
			}
			i++
			return args[i], nil
		}
		switch {
		case a == "--window-row" || strings.HasPrefix(a, "--window-row="):
			v, err := val()
			if err != nil {
				return err
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("--window-row needs a number: %s", v)
			}
			opts.WinRow = n
		case a == "--root" || strings.HasPrefix(a, "--root="):
			v, err := val()
			if err != nil {
				return err
			}
			opts.Root = v
		case a == "--as65":
			return fmt.Errorf("the Go build has no as65 fallback: install cc65 or use tools/build_runtime.py")
		default:
			return fmt.Errorf("unrecognised argument %q", a)
		}
	}
	return buildruntime.Run(opts, logf)
}

// cmdFetchDemo downloads the 1991 DOS shareware demo and builds config/strings.json:
// awnes fetch-demo [OUT_DIR] [--strings PATH] [--url URL].
func cmdFetchDemo(args []string) error {
	outDir := "data"
	stringsPath := filepath.Join("config", "strings.json")
	url := fetch.DemoURL
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		val := func() (string, error) {
			if j := strings.Index(a, "="); j >= 0 {
				return a[j+1:], nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("flag needs an argument: %s", a)
			}
			i++
			return args[i], nil
		}
		switch {
		case a == "--strings" || strings.HasPrefix(a, "--strings="):
			v, err := val()
			if err != nil {
				return err
			}
			stringsPath = v
		case a == "--url" || strings.HasPrefix(a, "--url="):
			v, err := val()
			if err != nil {
				return err
			}
			url = v
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unrecognised argument %q", a)
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) > 1 {
		return fmt.Errorf("too many positional arguments")
	}
	if len(pos) == 1 {
		outDir = pos[0]
	}
	return fetch.FetchDemo(outDir, stringsPath, url, logf)
}

// cmdFetchFull extracts the Amiga full-game data from a local Steam 20th
// Anniversary Edition install (or --from DIR) and builds config/strings.json:
// awnes fetch-full [OUT_DIR] [--from DIR] [--strings PATH].
func cmdFetchFull(args []string) error {
	outDir := "data-full"
	fromDir := ""
	stringsPath := filepath.Join("config", "strings.json")
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		val := func() (string, error) {
			if j := strings.Index(a, "="); j >= 0 {
				return a[j+1:], nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("flag needs an argument: %s", a)
			}
			i++
			return args[i], nil
		}
		switch {
		case a == "--from" || strings.HasPrefix(a, "--from="):
			v, err := val()
			if err != nil {
				return err
			}
			fromDir = v
		case a == "--strings" || strings.HasPrefix(a, "--strings="):
			v, err := val()
			if err != nil {
				return err
			}
			stringsPath = v
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unrecognised argument %q", a)
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) > 1 {
		return fmt.Errorf("too many positional arguments")
	}
	if len(pos) == 1 {
		outDir = pos[0]
	}
	return fetch.FetchFull(outDir, fromDir, stringsPath, logf)
}
