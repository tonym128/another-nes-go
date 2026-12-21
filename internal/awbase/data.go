package awbase

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tonym128/another-nes-go/internal/bytekiller"
)

// Entry is one MEMLIST.BIN resource directory entry.
type Entry struct {
	Num, State, Type, Rank, Bank int
	Offset, Packed, Size         uint32
}

// FindFile finds a file in dir by name, ignoring case (the demo files come
// as MEMLIST.BIN / BANK01 ... in any letter case).
func FindFile(dir, name string) (string, bool) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	for _, e := range ents {
		if strings.EqualFold(e.Name(), name) {
			return filepath.Join(dir, e.Name()), true
		}
	}
	return "", false
}

// ReadMemlist reads the MEMLIST.BIN directory of a data dir.
func ReadMemlist(dir string) ([]Entry, error) {
	path, ok := FindFile(dir, "memlist.bin")
	if !ok {
		return nil, fmt.Errorf("no MEMLIST.BIN in %s", dir)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for i := 0; i+20 <= len(raw); i += 20 {
		e := raw[i : i+20]
		if e[0] == 0xFF {
			break
		}
		entries = append(entries, Entry{
			Num: len(entries), State: int(e[0]), Type: int(e[1]),
			Rank: int(e[6]), Bank: int(e[7]),
			Offset: uint32(e[8])<<24 | uint32(e[9])<<16 | uint32(e[10])<<8 | uint32(e[11]),
			Packed: uint32(e[12])<<24 | uint32(e[13])<<16 | uint32(e[14])<<8 | uint32(e[15]),
			Size:   uint32(e[16])<<24 | uint32(e[17])<<16 | uint32(e[18])<<8 | uint32(e[19]),
		})
	}
	return entries, nil
}

// Data is a demo data directory: MEMLIST.BIN plus the BANKxx files, with
// per-resource caching and ByteKiller unpacking.
type Data struct {
	Dir     string
	Entries []Entry
	cache   map[int][]byte
}

// OpenData reads a data directory's MEMLIST.BIN.
func OpenData(dir string) (*Data, error) {
	entries, err := ReadMemlist(dir)
	if err != nil {
		return nil, err
	}
	return &Data{Dir: dir, Entries: entries, cache: map[int][]byte{}}, nil
}

// Load returns a resource's unpacked bytes (ByteKiller-decompressed when the
// entry says it is packed), cached after the first read.
func (d *Data) Load(num int) ([]byte, error) {
	if data, ok := d.cache[num]; ok {
		return data, nil
	}
	if num >= len(d.Entries) {
		return nil, fmt.Errorf("resource 0x%02X is not in MEMLIST.BIN", num)
	}
	e := d.Entries[num]
	if e.Bank == 0 {
		return nil, fmt.Errorf("resource 0x%02X has no bank", num)
	}
	path, ok := FindFile(d.Dir, fmt.Sprintf("bank%02x", e.Bank))
	if !ok {
		return nil, fmt.Errorf("BANK%02X is missing (resource 0x%02X)", e.Bank, num)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	off, packed := int(e.Offset), int(e.Packed)
	if off+packed > len(raw) {
		return nil, fmt.Errorf("BANK%02X is too short for resource 0x%02X", e.Bank, num)
	}
	chunk := raw[off : off+packed]
	var data []byte
	if e.Packed == e.Size {
		data = chunk
	} else {
		data, err = bytekiller.Decompress(chunk)
		if err != nil {
			return nil, err
		}
		if uint32(len(data)) != e.Size {
			return nil, fmt.Errorf("resource 0x%02X unpacked to %d bytes, expected %d", num, len(data), e.Size)
		}
	}
	d.cache[num] = data
	return data, nil
}
