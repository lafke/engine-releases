package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	for _, windows := range []bool{false, true} {
		dir := t.TempDir()
		dest := t.TempDir()
		binary := "lafke-engine"
		if windows {
			binary += ".exe"
		}
		for _, name := range []string{binary, "LICENSE"} {
			if e := os.WriteFile(filepath.Join(dir, name), []byte(name), 0755); e != nil {
				t.Fatal(e)
			}
		}
		path := filepath.Join(dir, "out")
		if e := run("pack", path, dir, windows); e != nil {
			t.Fatal(e)
		}
		if e := run("unpack", path, dest, windows); e != nil {
			t.Fatal(e)
		}
		for _, name := range []string{binary, "LICENSE"} {
			b, e := os.ReadFile(filepath.Join(dest, name))
			if e != nil || !bytes.Equal(b, []byte(name)) {
				t.Fatal(name, e)
			}
		}
		if run("unpack", path, dest, windows) == nil {
			t.Fatal("overwrote files")
		}
	}
}

type entry struct {
	name, content string
	link          bool
}

// fixture writes an archive without using pack, so invalid layouts can be built.
func fixture(t *testing.T, windows bool, entries ...entry) string {
	t.Helper()
	var buffer bytes.Buffer
	var closers []io.Closer
	if windows {
		z := zip.NewWriter(&buffer)
		closers = []io.Closer{z}
		for _, e := range entries {
			// Stored, so a changed byte breaks only the checksum.
			h := &zip.FileHeader{Name: e.name, Method: zip.Store}
			if e.link {
				h.CreatorVersion, h.ExternalAttrs = 3<<8, 0120777<<16
			}
			w, err := z.CreateHeader(h)
			if err == nil {
				_, err = io.WriteString(w, e.content)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	} else {
		g := gzip.NewWriter(&buffer)
		w := tar.NewWriter(g)
		closers = []io.Closer{w, g}
		for _, e := range entries {
			h := &tar.Header{Name: e.name, Mode: 0644, Size: int64(len(e.content)), Typeflag: tar.TypeReg}
			if e.link {
				h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, e.content, 0
				e.content = ""
			}
			err := w.WriteHeader(h)
			if err == nil {
				_, err = io.WriteString(w, e.content)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, c := range closers {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "archive")
	if err := os.WriteFile(path, buffer.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func rewrite(t *testing.T, path string, edit func([]byte) []byte) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err == nil {
		err = os.WriteFile(path, edit(data), 0600)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func binaryName(windows bool) string {
	if windows {
		return "lafke-engine.exe"
	}
	return "lafke-engine"
}

func rejected(t *testing.T, path string, windows bool) string {
	t.Helper()
	dest := t.TempDir()
	if run("unpack", path, dest, windows) == nil {
		t.Error("accepted", path, windows)
	}
	return dest
}

func TestMembers(t *testing.T) {
	for _, windows := range []bool{false, true} {
		binary := binaryName(windows)
		base := []entry{{name: binary, content: "ok"}, {name: "LICENSE", content: "ok"}}
		dest := t.TempDir()
		if err := run("unpack", fixture(t, windows, base...), dest, windows); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(filepath.Join(dest, binary)); err != nil || string(data) != "ok" {
			t.Fatal(string(data), err)
		}
		for _, extra := range []string{"LICENSE", "tests/sample", "../escape", ".env", "debug.pdb"} {
			path := fixture(t, windows, append(base, entry{name: extra, content: "ok"})...)
			dest := rejected(t, path, windows)
			if _, err := os.Stat(filepath.Join(dest, binary)); !os.IsNotExist(err) {
				t.Error("installed", extra)
			}
		}
	}
}

func TestLinksAreNotMembers(t *testing.T) {
	for _, windows := range []bool{false, true} {
		rejected(t, fixture(t, windows, entry{"LICENSE", "target", true},
			entry{name: binaryName(windows), content: "ok"}), windows)
	}
}

func TestChecksumMismatch(t *testing.T) {
	for _, windows := range []bool{false, true} {
		path := fixture(t, windows, entry{name: "LICENSE", content: "fixture"},
			entry{name: binaryName(windows), content: "program"})
		rewrite(t, path, func(data []byte) []byte {
			if windows {
				return bytes.Replace(data, []byte("fixture"), []byte("changed"), 1)
			}
			data[len(data)-8] ^= 1
			return data
		})
		rejected(t, path, windows)
	}
}

func TestTruncatedAndBroken(t *testing.T) {
	path := fixture(t, false, entry{name: "LICENSE", content: "ok"}, entry{name: "lafke-engine", content: "ok"})
	rewrite(t, path, func(data []byte) []byte { return data[:len(data)-4] })
	rejected(t, path, false)
	for _, content := range []string{"", "broken"} {
		for _, windows := range []bool{false, true} {
			rewrite(t, path, func([]byte) []byte { return []byte(content) })
			rejected(t, path, windows)
		}
	}
}

// An archive from another producer checks that the reader is not tied to pack.
func TestSystemTar(t *testing.T) {
	tool, err := exec.LookPath("tar")
	if err != nil || runtime.GOOS != "linux" {
		t.Skip("needs tar on Linux")
	}
	directory := t.TempDir()
	for _, name := range []string{"LICENSE", "lafke-engine"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, format := range []string{"gnu", "ustar", "posix"} {
		path := filepath.Join(t.TempDir(), "archive")
		command := exec.Command(tool, "--format="+format, "-czf", path, "-C", directory, "LICENSE", "lafke-engine")
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
		if err := run("unpack", path, t.TempDir(), false); err != nil {
			t.Error(format, err)
		}
	}
}
