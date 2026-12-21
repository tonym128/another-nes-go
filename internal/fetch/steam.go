package fetch

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// AppID is the Steam appid for Another World: 20th Anniversary Edition.
const AppID = "233550"

var (
	folderHints  = []string{"another world", "out of this world"}
	vdfPathRe    = regexp.MustCompile(`"(?:path|\d+)"\s+"((?:[^"\\]|\\.)*)"`)
	installDirRe = regexp.MustCompile(`"installdir"\s+"((?:[^"\\]|\\.)*)"`)
)

func steamRoots() []string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		var roots []string
		for _, key := range []string{
			`HKCU\Software\Valve\Steam`,
			`HKLM\SOFTWARE\WOW6432Node\Valve\Steam`,
			`HKLM\SOFTWARE\Valve\Steam`,
		} {
			for _, val := range []string{"SteamPath", "InstallPath"} {
				if p := queryWindowsReg(key, val); p != "" {
					roots = append(roots, p)
				}
			}
		}
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			if base := os.Getenv(env); base != "" {
				roots = append(roots, filepath.Join(base, "Steam"))
			}
		}
		roots = append(roots, `C:\Program Files (x86)\Steam`)
		return roots
	case "darwin":
		if home == "" {
			return nil
		}
		return []string{filepath.Join(home, "Library", "Application Support", "Steam")}
	default:
		var roots []string
		if home != "" {
			roots = append(roots,
				filepath.Join(home, ".steam", "steam"),
				filepath.Join(home, ".local", "share", "Steam"),
				filepath.Join(home, "snap", "steam", "common", ".local", "share", "Steam"),
				filepath.Join(home, "snap", "steam"),
				filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
			)
		}
		if env := os.Getenv("STEAM_DIR"); env != "" {
			roots = append(roots, env)
		} else if env := os.Getenv("STEAMDATA"); env != "" {
			roots = append(roots, env)
		}
		return roots
	}
}

func queryWindowsReg(key, val string) string {
	out, err := exec.Command("reg", "query", key, "/v", val).Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.Contains(strings.ToLower(line), strings.ToLower(val)) {
			continue
		}
		idx := strings.Index(line, "REG_SZ")
		if idx < 0 {
			idx = strings.Index(line, "REG_EXPAND_SZ")
			if idx < 0 {
				continue
			}
			return filepath.FromSlash(strings.TrimSpace(line[idx+len("REG_EXPAND_SZ"):]))
		}
		return filepath.FromSlash(strings.TrimSpace(line[idx+len("REG_SZ"):]))
	}
	return ""
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func canonicalDir(p string) string {
	if rp, err := filepath.EvalSymlinks(p); err == nil {
		return rp
	}
	return filepath.Clean(p)
}

func parseLibraryVDF(text string) []string {
	matches := vdfPathRe.FindAllStringSubmatch(text, -1)
	var out []string
	for _, m := range matches {
		p := strings.ReplaceAll(m[1], `\\`, `\`)
		p = strings.ReplaceAll(p, `\/`, `/`)
		if filepath.IsAbs(p) && !strings.Contains(strings.ToLower(p), "steamapps") {
			out = append(out, filepath.Join(p, "steamapps"))
		}
	}
	return out
}

func libraryDirs(steam string) []string {
	raw := []string{filepath.Join(steam, "steamapps")}
	lf := filepath.Join(steam, "steamapps", "libraryfolders.vdf")
	if data, err := os.ReadFile(lf); err == nil {
		raw = append(raw, parseLibraryVDF(string(data))...)
	}
	seen := make(map[string]bool)
	var out []string
	for _, d := range raw {
		if !isDir(d) {
			continue
		}
		c := canonicalDir(d)
		if !seen[c] {
			seen[c] = true
			out = append(out, d)
		}
	}
	return out
}

func parseManifestInstallDir(text string) string {
	m := installDirRe.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	return strings.ReplaceAll(m[1], `\\`, `\`)
}

func manifestDir(steamapps string) string {
	mf := filepath.Join(steamapps, fmt.Sprintf("appmanifest_%s.acf", AppID))
	data, err := os.ReadFile(mf)
	if err != nil {
		return ""
	}
	d := parseManifestInstallDir(string(data))
	if d == "" {
		return ""
	}
	p := filepath.Join(steamapps, "common", d)
	if isDir(p) {
		return p
	}
	return ""
}

// FindSteamGame locates Another World: 20th Anniversary Edition across every
// local Steam library.
func FindSteamGame(log func(string, ...any)) string {
	seen := make(map[string]bool)
	for _, steam := range steamRoots() {
		if !isDir(steam) {
			continue
		}
		for _, steamapps := range libraryDirs(steam) {
			c := canonicalDir(steamapps)
			if seen[c] {
				continue
			}
			seen[c] = true
			if d := manifestDir(steamapps); d != "" {
				log("found via app manifest: %s", d)
				return d
			}
			common := filepath.Join(steamapps, "common")
			entries, err := os.ReadDir(common)
			if err != nil {
				continue
			}
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				if e.IsDir() {
					names = append(names, e.Name())
				}
			}
			sort.Strings(names)
			for _, name := range names {
				low := strings.ToLower(name)
				for _, h := range folderHints {
					if strings.Contains(low, h) {
						d := filepath.Join(common, name)
						log("found by folder name: %s", d)
						return d
					}
				}
			}
		}
	}
	return ""
}

// FetchFull locates Another World: 20th Anniversary Edition (either via fromDir
// or by auto-detecting Steam) and extracts its Amiga data into outDir and its
// strings into stringsPath.
func FetchFull(outDir, fromDir, stringsPath string, log func(string, ...any)) error {
	if outDir == "" {
		outDir = "data-full"
	}
	src := fromDir
	if src == "" {
		src = FindSteamGame(log)
	}
	if src == "" {
		return fmt.Errorf(
			"Another World: 20th Anniversary Edition not found in any Steam library (appid %s).\n"+
				"Install it through Steam, or pass the install folder directly:\n"+
				"  awnes fetch-full --from \"<install dir>\" %s",
			AppID, outDir)
	}
	log("extracting from %s", src)
	return ExtractAmiga(src, outDir, stringsPath, log)
}
