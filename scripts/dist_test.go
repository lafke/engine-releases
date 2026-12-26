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

func TestReceipt(t *testing.T) {
	dir := t.TempDir()
	info, binary, archive := filepath.Join(dir, "info.json"), filepath.Join(dir, "engine"), filepath.Join(dir, "sample.zip")
	write := func(p, s string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(binary, "engine")
	write(archive, "archive")
	hash, err := digest(binary)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{"version": "dev", "protocol": 1, "sha256": hash, "build": map[string]string{"revision": "engine-sha"}}
	check := func() error {
		b, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		write(info, string(b))
		return run([]string{"receipt", info, binary, archive, "dev", "engine-sha", "cli-sha"})
	}
	for k, v := range map[string]any{"version": "other", "protocol": true, "sha256": "other", "build": map[string]string{"revision": "other"}} {
		old := fields[k]
		fields[k] = v
		if check() == nil {
			t.Fatalf("accepted wrong %s", k)
		}
		fields[k] = old
	}
	if _, err := os.Stat(archive + ".native"); !os.IsNotExist(err) {
		t.Fatal("unexpected receipt")
	}
	if err := check(); err != nil {
		t.Fatal(err)
	}
	sum, err := digest(archive)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(archive + ".native")
	if err != nil || string(b) != "dev engine-sha cli-sha "+sum+"  sample.zip\n" {
		t.Fatal("receipt mismatch")
	}
}
