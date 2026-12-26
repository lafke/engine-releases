package main

import (
	"bytes"
	"os"
	"path/filepath"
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
