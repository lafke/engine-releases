// Command dist creates release manifests and checks native records and draft assets.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var mismatch = errors.New("unexpected distribution contents")

func archives() []string {
	var names []string
	for _, system := range []string{"darwin", "linux", "windows"} {
		ext := ".tar.gz"
		if system == "windows" {
			ext = ".zip"
		}
		for _, arch := range []string{"amd64", "arm64"} {
			names = append(names, "lafke-engine_"+system+"_"+arch+ext)
		}
	}
	return names
}
func digest(path string) (string, error) {
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return "", mismatch
	}
	f, e := os.Open(path)
	if e != nil {
		return "", mismatch
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", mismatch
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

type asset struct{ Name, State, Digest string }
type draft struct {
	Draft  bool
	Tag    string `json:"tag_name"`
	Assets []asset
}

func assets(dir, tag string, input io.Reader) error {
	names := archives()
	if tag == "--intermediate" {
		for _, n := range names {
			names = append(names, n+".native")
		}
	} else {
		names = append(names, "checksums.txt", "engine-manifest.json")
	}
	names = append(names, "lafke-engine.spdx.json")
	items, e := os.ReadDir(dir)
	if e != nil || len(items) != len(names) {
		return mismatch
	}
	sums := map[string]string{}
	for _, name := range names {
		sum, e := digest(filepath.Join(dir, name))
		if e != nil {
			return e
		}
		sums[name] = "sha256:" + sum
	}
	if tag == "--intermediate" || tag == "--local" {
		return nil
	}
	var d draft
	b, e := io.ReadAll(input)
	if e != nil || json.Unmarshal(b, &d) != nil || !d.Draft || d.Tag != tag || len(d.Assets) != len(sums) {
		return mismatch
	}
	for _, a := range d.Assets {
		sum, ok := sums[a.Name]
		if !ok || a.State != "uploaded" || a.Digest != sum {
			return mismatch
		}
		delete(sums, a.Name)
	}
	return nil
}
func record(version, engine, cli, sum, name string) string {
	return fmt.Sprintf("%s %s %s %s  %s\n", version, engine, cli, sum, name)
}

func receipt(info, binary, archive, version, engine, cli string) error {
	b, err := os.ReadFile(info)
	if err != nil {
		return err
	}
	var fields map[string]any
	if json.Unmarshal(b, &fields) != nil {
		return mismatch
	}
	hash, err := digest(binary)
	if err != nil {
		return err
	}
	if fields["version"] != version || fields["protocol"] != float64(1) || fields["sha256"] != hash {
		return errors.New("CLI selected the wrong engine")
	}
	build, _ := fields["build"].(map[string]any)
	if build["revision"] != engine || engine == "" || cli == "" {
		return errors.New("CLI reported a different engine revision")
	}
	sum, err := digest(archive)
	if err != nil {
		return err
	}
	line := record(version, engine, cli, sum, filepath.Base(archive))
	for _, r := range line {
		if r > 127 {
			return mismatch
		}
	}
	if err := os.WriteFile(archive+".native", []byte(line), 0644); err != nil {
		return err
	}
	fmt.Println("CLI verified protocol 1 and binary SHA-256")
	return nil
}

func native(dir, tag, engine, cli string) error {
	for _, name := range archives() {
		path := filepath.Join(dir, name)
		sum, e := digest(path)
		if e != nil {
			return e
		}
		b, e := os.ReadFile(path + ".native")
		if e != nil || string(b) != record(tag, engine, cli, sum, name) {
			return mismatch
		}
	}
	return nil
}
func manifest(dir, tag, protocol string) error {
	var p int
	if json.Unmarshal([]byte(protocol), &p) != nil || p < 1 {
		return mismatch
	}
	files, e := os.ReadDir(dir)
	if e != nil {
		return e
	}
	sums := map[string]string{}
	for _, f := range files {
		n := f.Name()
		if strings.HasPrefix(n, "lafke-engine_") && (strings.HasSuffix(n, ".tar.gz") || strings.HasSuffix(n, ".zip")) {
			s, e := digest(filepath.Join(dir, n))
			if e != nil {
				return e
			}
			sums[n] = s
		}
	}
	b, e := json.MarshalIndent(struct {
		Version  string            `json:"version"`
		Protocol int               `json:"protocol"`
		Archives map[string]string `json:"archives"`
	}{tag, p, sums}, "", "  ")
	if e != nil {
		return e
	}
	b = append(b, '\n')
	if e = os.WriteFile(filepath.Join(dir, "engine-manifest.json"), b, 0644); e != nil {
		return e
	}
	_, e = os.Stdout.Write(b)
	return e
}
func run(a []string) error {
	switch {
	case len(a) == 7 && a[0] == "receipt":
		return receipt(a[1], a[2], a[3], a[4], a[5], a[6])
	case len(a) == 3 && a[0] == "assets":
		return assets(a[1], a[2], os.Stdin)
	case len(a) == 5 && a[0] == "native":
		return native(a[1], a[2], a[3], a[4])
	case len(a) == 4 && a[0] == "manifest":
		return manifest(a[1], a[2], a[3])
	}
	return errors.New("usage: dist assets|native|receipt|manifest directory arguments...")
}
func main() {
	if e := run(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
