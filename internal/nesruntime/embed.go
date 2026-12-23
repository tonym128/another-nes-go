// Package nesruntime carries the prebuilt 6502 runtime banks so the awnes
// binary works standalone; --runtime DIR overrides them with freshly built
// files. Built by tools/build_runtime.py (Go port: awnes buildruntime).
package nesruntime

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
)

// Runtime is the six runtime binaries of one build.
type Runtime struct {
	Util    []byte
	Ext     []byte
	Fixed   []byte
	Uploads [4][]byte
}

//go:embed util.bin ext.bin fixed.bin upload0.bin upload1.bin upload2.bin upload3.bin
var files embed.FS

// Embedded returns the runtime compiled into the binary.
func Embedded() (Runtime, error) {
	var rt Runtime
	var err error
	rt.Util, err = files.ReadFile("util.bin")
	if err != nil {
		return rt, err
	}
	rt.Ext, err = files.ReadFile("ext.bin")
	if err != nil {
		return rt, err
	}
	rt.Fixed, err = files.ReadFile("fixed.bin")
	if err != nil {
		return rt, err
	}
	for i := 0; i < 4; i++ {
		rt.Uploads[i], err = files.ReadFile(fmt.Sprintf("upload%d.bin", i))
		if err != nil {
			return rt, err
		}
	}
	return rt, nil
}

// Load reads the runtime from a directory (the --runtime override).
func Load(dir string) (Runtime, error) {
	var rt Runtime
	read := func(name string, dst *[]byte) error {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		*dst = b
		return nil
	}
	if err := read("util.bin", &rt.Util); err != nil {
		return rt, err
	}
	if err := read("ext.bin", &rt.Ext); err != nil {
		return rt, err
	}
	if err := read("fixed.bin", &rt.Fixed); err != nil {
		return rt, err
	}
	for i := 0; i < 4; i++ {
		if err := read(fmt.Sprintf("upload%d.bin", i), &rt.Uploads[i]); err != nil {
			return rt, err
		}
	}
	return rt, nil
}
