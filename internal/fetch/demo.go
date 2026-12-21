package fetch

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// DemoURL is the public 1991 shareware DOS demo archive on the Internet Archive.
const DemoURL = "https://archive.org/download/msdos_OOTWDEMO_shareware/OOTWDEMO.zip"

// FetchDemo downloads the 1991 Another World DOS demo zip, extracts MEMLIST.BIN,
// BANKxx and DEMO3.JOY into outDir, and (when stringsPath != "") unpacks
// OOTWDEMO.EXE to write/merge strings.json.
func FetchDemo(outDir, stringsPath, url string, log func(string, ...any)) error {
	if outDir == "" {
		outDir = "data"
	}
	if url == "" {
		url = DemoURL
	}
	log("[+] Downloading the 1991 Another World DOS demo")
	log("    %s", url)

	client := &http.Client{Timeout: 60 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 another-nes")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download failed: %w\nCopy MEMLIST.BIN, BANK01/02/05/06/0D and DEMO3.JOY from your own copy of the demo into %s instead", err, outDir)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: HTTP %s\nCopy MEMLIST.BIN, BANK01/02/05/06/0D and DEMO3.JOY from your own copy of the demo into %s instead", resp.Status, outDir)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	log("[+] Downloaded %d bytes, extracting...", len(data))

	return ExtractDemoZip(data, outDir, stringsPath, log)
}

// ExtractDemoZip extracts the demo files and strings from a downloaded
// OOTWDEMO.zip payload.
func ExtractDemoZip(zipBytes []byte, outDir, stringsPath string, log func(string, ...any)) error {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return fmt.Errorf("open demo zip: %w", err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	var found []string
	hasMemlist := false
	var exeBytes []byte

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := path.Base(strings.ReplaceAll(f.Name, "\\", "/"))
		low := strings.ToLower(base)
		if low == "" || low == "." {
			continue
		}
		wantData := low == "memlist.bin" || low == "demo3.joy" || (strings.HasPrefix(low, "bank") && len(low) <= 7)
		wantExe := low == "ootwdemo.exe"
		if !wantData && !wantExe {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		if wantExe {
			exeBytes = content
			continue
		}
		up := strings.ToUpper(base)
		dest := filepath.Join(outDir, up)
		if err := os.WriteFile(dest, content, 0o644); err != nil {
			return err
		}
		found = append(found, up)
		if up == "MEMLIST.BIN" {
			hasMemlist = true
		}
		log("    -> %s (%d bytes)", up, len(content))
	}
	if !hasMemlist {
		return fmt.Errorf("the archive had no MEMLIST.BIN")
	}
	if stringsPath != "" {
		if len(exeBytes) == 0 {
			return fmt.Errorf("the archive had no OOTWDEMO.EXE for string extraction")
		}
		strs, err := ExtractDOSDemoStrings(exeBytes)
		if err != nil {
			return fmt.Errorf("extract demo strings: %w", err)
		}
		nExt, nTot, err := WriteStringsJSON(stringsPath, strs, true)
		if err != nil {
			return err
		}
		log("    -> %s (%d demo strings extracted, %d total)", stringsPath, nExt, nTot)
	}
	log("[SUCCESS] %d files in %s — now run: make", len(found), outDir)
	return nil
}
