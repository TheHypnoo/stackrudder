// Build deterministic archives so the reviewed Homebrew checksums can be
// compared to the independently built release before it is uploaded.
package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: archive DIR")
	}
	if err := archive(os.Stdout, os.Args[1]); err != nil {
		log.Fatal(err)
	}
}

func archive(out io.Writer, dir string) error {
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	files, err := os.ReadDir(dir) // sorted by name
	if err != nil {
		return err
	}
	for _, file := range files {
		name := file.Name()
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		h := tar.Header{Name: filepath.Base(dir) + "/" + name, Size: int64(len(body)), Mode: 0o644, Format: tar.FormatUSTAR}
		if name == "stackrudder" || name == "stackrudder.exe" || name == "install.sh" {
			h.Mode = 0o755
		}
		if err := tw.WriteHeader(&h); err != nil {
			return err
		}
		if _, err := tw.Write(body); err != nil {
			return err
		}
	}
	return errors.Join(tw.Close(), gz.Close())
}
