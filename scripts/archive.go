// Command archive packs and verifies the two files allowed in a native release.
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

var invalid = errors.New("archive_contents: FAIL")

func main() {
	if len(os.Args) != 5 || run(os.Args[1], os.Args[2], os.Args[3], os.Args[4] == "windows") != nil {
		fmt.Fprintln(os.Stderr, invalid)
		os.Exit(1)
	}
}
func run(action, path, work string, windows bool) error {
	binary := "lafke-engine"
	if windows {
		binary += ".exe"
	}
	if action == "pack" {
		f, e := os.Create(path)
		if e != nil {
			return e
		}
		e = pack(f, windows, filepath.Join(work, binary), filepath.Join(work, "LICENSE"))
		closeErr := f.Close()
		if e != nil {
			return e
		}
		return closeErr
	}
	if action != "unpack" {
		return invalid
	}
	// Stage the contents privately until names, types, counts and checksums all pass.
	dir, e := os.MkdirTemp(work, ".verify-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	want := map[string]bool{binary: true, "LICENSE": true}
	stage := func(name string, mode os.FileMode, r io.Reader) error {
		if !want[name] {
			return invalid
		}
		delete(want, name)
		if name == "LICENSE" || windows {
			mode = 0600
		}
		return copyFile(filepath.Join(dir, name), mode&0755, r)
	}
	if windows {
		e = readZip(path, stage)
	} else {
		e = readTar(path, stage)
	}
	if e != nil || len(want) != 0 {
		return invalid
	}
	for _, n := range []string{"LICENSE", binary} {
		if e = install(dir, work, n); e != nil {
			return e
		}
	}
	return nil
}
func copyFile(path string, mode os.FileMode, r io.Reader) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if e != nil {
		return e
	}
	n, e := io.Copy(f, r)
	closed := f.Close()
	if e != nil || n == 0 {
		return invalid
	}
	return closed
}
func install(dir, work, name string) error {
	f, e := os.Open(filepath.Join(dir, name))
	if e != nil {
		return e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil {
		return e
	}
	return copyFile(filepath.Join(work, name), info.Mode(), f)
}

type stageFile func(string, os.FileMode, io.Reader) error

func readZip(path string, stage stageFile) error {
	z, e := zip.OpenReader(path)
	if e != nil {
		return e
	}
	defer z.Close()
	if len(z.File) != 2 {
		return invalid
	}
	for _, f := range z.File {
		kind := f.ExternalAttrs >> 16 & 0170000
		if !f.Mode().IsRegular() || kind != 0 && kind != 0100000 || f.UncompressedSize64 == 0 {
			return invalid
		}
		r, e := f.Open()
		if e != nil {
			return e
		}
		e = stage(f.Name, f.Mode(), r)
		r.Close()
		if e != nil {
			return e
		}
	}
	return nil
}

type counted struct {
	io.Reader
	n int64
}

func (c *counted) Read(p []byte) (int, error) { n, e := c.Reader.Read(p); c.n += int64(n); return n, e }
func readTar(path string, stage stageFile) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	g, e := gzip.NewReader(f)
	if e != nil {
		return e
	}
	defer g.Close()
	counter := &counted{g, 0}
	r := tar.NewReader(counter)
	for i := 0; i < 2; i++ {
		h, e := r.Next()
		if e != nil || h.Typeflag != tar.TypeReg || h.Size <= 0 {
			return invalid
		}
		if e = stage(h.Name, os.FileMode(h.Mode), r); e != nil {
			return e
		}
	}
	// Require two end blocks. Read to gzip EOF to check the CRC and reject appended data.
	end := (counter.n + 511) / 512 * 512
	if _, e = r.Next(); e != io.EOF || counter.n != end+1024 {
		return invalid
	}
	buf := make([]byte, 32768)
	for {
		n, e := g.Read(buf)
		for _, b := range buf[:n] {
			if b != 0 {
				return invalid
			}
		}
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
	}
}
func pack(out io.Writer, windows bool, paths ...string) error {
	var z *zip.Writer
	var t *tar.Writer
	var gz *gzip.Writer
	if windows {
		z = zip.NewWriter(out)
	} else {
		gz = gzip.NewWriter(out)
		t = tar.NewWriter(gz)
	}
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return err
		}
		var w io.Writer
		if windows {
			h, e := zip.FileInfoHeader(info)
			if e != nil {
				return e
			}
			h.Method = zip.Deflate
			w, err = z.CreateHeader(h)
		} else {
			h, e := tar.FileInfoHeader(info, "")
			if e != nil {
				return e
			}
			err = t.WriteHeader(h)
			w = t
		}
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, f)
		f.Close()
		if err != nil {
			return err
		}
	}
	if windows {
		return z.Close()
	}
	if err := t.Close(); err != nil {
		return err
	}
	return gz.Close()
}
