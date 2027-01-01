package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const lock = `# generated
version = 4

[[package]]
name = "engine"
version = "1.0.0"
dependencies = [
 "dep",
]

[[package]]
name = "dep"
version = "1.2.3"
source = "registry+https://example.invalid"
checksum = "abc"

[[package]]
name = "grammar"
version = "0.1.0"
source = "git+https://example.invalid/g?rev=f00#f00"
`

const inventory = `{"spdxVersion":"SPDX-2.3","packages":[
{"name":"dep","versionInfo":"1.2.3","checksums":[{"algorithm":"SHA256","checksumValue":"abc"}]},
{"name":"grammar","versionInfo":"0.1.0","annotations":[{"comment":"lafke:source.resolved=f00"}]}]}`

func TestSBOM(t *testing.T) {
	directory := t.TempDir()
	check := func(lockText, document string) error {
		paths := [2]string{filepath.Join(directory, "Cargo.lock"), filepath.Join(directory, "sbom.json")}
		for i, text := range []string{lockText, document} {
			if err := os.WriteFile(paths[i], []byte(text), 0600); err != nil {
				t.Fatal(err)
			}
		}
		_, err := checkSBOM(paths[0], paths[1])
		return err
	}
	if err := check(lock, inventory); err != nil {
		t.Fatal(err)
	}
	for _, edit := range [][2]string{
		{"SPDX-2.3", "SPDX-2.2"}, {`"abc"`, `"abd"`}, {"resolved=f00", "resolved=f01"},
		{`"1.2.3"`, `"1.2.4"`}, {`"grammar","versionInfo":"0.1.0"`, `"dep","versionInfo":"1.2.3"`},
		{"SHA256", "SHA1"},
	} {
		if check(lock, replace(t, inventory, edit)) == nil {
			t.Error("accepted", edit)
		}
	}
	for _, text := range []string{"", "[metadata]\n", replace(t, lock, [2]string{`"1.2.3"`, "1.2.3"}), lock + "other = \"x\"\n"} {
		if check(text, inventory) == nil {
			t.Error("read", text)
		}
	}
}

// replace edits text that must contain the old value.
func replace(t *testing.T, text string, edit [2]string) string {
	t.Helper()
	if !strings.Contains(text, edit[0]) {
		t.Fatal("missing", edit[0])
	}
	return strings.Replace(text, edit[0], edit[1], 1)
}

func TestMetadata(t *testing.T) {
	good := `{"version":"v1","protocol":1,"build":{"revision":"r","dirty":false,"profile":"release",` +
		`"release_rulepacks":true,"research":false,"rulepack_tool":false,"os":"macos","arch":"aarch64"}}`
	if err := metadata([]byte(good), "v1", "darwin", "arm64", "r"); err != nil {
		t.Fatal(err)
	}
	for _, edit := range [][2]string{{`"protocol":1`, `"protocol":1.0`}, {`"protocol":1`, `"protocol":true`},
		{`"dirty":false`, `"dirty":0`}, {`"research":false`, `"research":true`}, {`"arch":"aarch64"`, `"arch":"x86_64"`}} {
		if metadata([]byte(replace(t, good, edit)), "v1", "darwin", "arm64", "r") == nil {
			t.Error("accepted", edit)
		}
	}
}

func TestHybridPin(t *testing.T) {
	ml, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		t.Fatal(err)
	}
	ec, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, err := ec.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	pin := append(ml.PublicKey().Bytes(), point...)
	if err := hybridPin(base64.StdEncoding.EncodeToString(pin)); err != nil {
		t.Fatal(err)
	}
	pin[len(pin)-133] = 0
	for _, bad := range [][]byte{nil, pin[:32], pin[:2592], pin} {
		if hybridPin(base64.StdEncoding.EncodeToString(bad)) == nil {
			t.Fatal("accepted invalid pin")
		}
	}
}
