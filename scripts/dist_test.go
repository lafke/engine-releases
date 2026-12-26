package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDraft(t *testing.T) {
	dir := t.TempDir()
	put := func(n, data string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(dir, n), []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	d := draft{Draft: true, Tag: "v1.2.3"}
	for _, n := range append(archives(), "checksums.txt", "engine-manifest.json", "lafke-engine.spdx.json") {
		put(n, n)
		sum, e := digest(filepath.Join(dir, n))
		if e != nil {
			t.Fatal(e)
		}
		d.Assets = append(d.Assets, asset{n, "uploaded", "sha256:" + sum})
	}
	check := func(want bool) {
		t.Helper()
		b, _ := json.Marshal(d)
		if (assets(dir, "v1.2.3", bytes.NewReader(b)) == nil) != want {
			t.Fatal("unexpected result")
		}
	}
	check(true)
	d.Draft = false
	check(false)
	d.Draft = true
	d.Tag = "other"
	check(false)
	d.Tag = "v1.2.3"
	orig := d.Assets[0]
	for _, bad := range []asset{d.Assets[1], {orig.Name, "open", orig.Digest}, {orig.Name, "uploaded", ""}} {
		d.Assets[0] = bad
		check(false)
	}
	d.Assets[0] = orig
	put(orig.Name, "changed")
	check(false)
	put(orig.Name, orig.Name)
	d.Assets = d.Assets[1:]
	check(false)
	if assets(dir, "--local", nil) != nil {
		t.Fatal("valid local set")
	}
	put("unexpected", "x")
	if assets(dir, "--local", nil) == nil {
		t.Fatal("extra file")
	}
}
func TestIntermediate(t *testing.T) {
	dir := t.TempDir()
	for _, n := range archives() {
		for _, s := range []string{"", ".native"} {
			if err := os.WriteFile(filepath.Join(dir, n+s), []byte("data"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "lafke-engine.spdx.json"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if assets(dir, "--intermediate", nil) != nil {
		t.Fatal("valid intermediate")
	}
	if err := os.WriteFile(filepath.Join(dir, "extra.native"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if assets(dir, "--intermediate", nil) == nil {
		t.Fatal("extra native")
	}
}
