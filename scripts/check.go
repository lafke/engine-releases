// Command check verifies packaged binaries, audit reports and the SBOM without
// printing key material or private source paths.
//
//	check package WORK OS ARCH TAG
//	check canary BINARY PACK
//	check audit REPORT OS ARCH
//	check audit-failure REPORT
//	check sbom SPDX
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

var required = []string{"api_surface", "credential_material", "debug_artifacts", "development",
	"diagnostics", "features", "format", "inputs", "masked_literals", "metadata", "protocol", "source_paths"}

// decode reads one JSON value and keeps numbers as written.
func decode(data []byte, value any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("data after the JSON value")
	}
	return nil
}

func object(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var value map[string]any
	return value, decode(data, &value)
}

// auditFailure names one failed check. It never echoes a report, an error or an
// arbitrary key from the runner.
func auditFailure(path string) error {
	report, err := object(path)
	if err == nil {
		checks, _ := report["checks"].(map[string]any)
		for _, key := range required {
			switch state := checks[key]; state {
			case "ERROR", "FAIL", "UNSUPPORTED":
				return fmt.Errorf("release_audit: %s %s", key, state)
			}
		}
	}
	return errors.New("Native package QA failed")
}

// auditPassed requires a complete report with every check passing.
func auditPassed(path, target string) error {
	failed := errors.New("release_audit: FAIL")
	report, err := object(path)
	if err != nil {
		return failed
	}
	for key, want := range map[string]string{"schema_version": "1", "violations": "0", "skipped": "0"} {
		if number, ok := report[key].(json.Number); !ok || number.String() != want {
			return failed
		}
	}
	checks, _ := report["checks"].(map[string]any)
	if report["status"] != "PASS" || report["target"] != target {
		return failed
	}
	for _, key := range required {
		if _, ok := checks[key]; !ok {
			return failed
		}
	}
	for _, state := range checks {
		if state != "PASS" {
			return failed
		}
	}
	return nil
}

func utf16le(text string) []byte {
	var out []byte
	for _, unit := range utf16.Encode([]rune(text)) {
		out = append(out, byte(unit), byte(unit>>8))
	}
	return out
}

func realPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
		return resolved, nil
	}
	return absolute, nil
}

func lowerASCII(data []byte) []byte {
	out := bytes.Clone(data)
	for i, c := range out {
		if c >= 'A' && c <= 'Z' {
			out[i] = c + 'a' - 'A'
		}
	}
	return out
}

func run(timeout time.Duration, input, pack, name string, args ...string) (stdout, stderr []byte, err error) {
	ctx := context.Background()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	command := exec.CommandContext(ctx, name, args...)
	var out, errs bytes.Buffer
	command.Stdin, command.Stdout, command.Stderr = strings.NewReader(input), &out, &errs
	if pack != "" {
		command.Env = append(os.Environ(), "LAFKE_RULEPACK="+pack)
	}
	err = command.Run()
	return out.Bytes(), errs.Bytes(), err
}

func revision() (string, error) {
	out, _, err := run(0, "", "", "git", "-C", "engine", "rev-parse", "HEAD")
	return strings.TrimSpace(string(out)), err
}

func metadata(data []byte, tag, platform, arch, commit string) error {
	invalid := errors.New("Unexpected release metadata")
	var version map[string]any
	if decode(data, &version) != nil {
		return invalid
	}
	system, machine := platform, "x86_64"
	if platform == "darwin" {
		system = "macos"
	}
	if arch == "arm64" {
		machine = "aarch64"
	}
	number, ok := version["protocol"].(json.Number)
	if !ok || number.String() != "1" || version["version"] != tag {
		return invalid
	}
	build, _ := version["build"].(map[string]any)
	for key, want := range map[string]any{"revision": commit, "dirty": false, "profile": "release",
		"release_rulepacks": true, "research": false, "rulepack_tool": false, "os": system, "arch": machine} {
		if build[key] != want {
			return invalid
		}
	}
	return nil
}

func expectedFinding(data []byte) error {
	var findings []struct {
		ID       string
		Location struct {
			File string
			Line int
		}
	}
	if err := json.Unmarshal(data, &findings); err != nil {
		return err
	}
	for _, f := range findings {
		if f.ID == "sast:py/command-injection" && f.Location.File == "sample.py" && f.Location.Line == 2 {
			return nil
		}
	}
	return errors.New("Missing expected SAST finding")
}

// releaseCanary is sealed offline with the release signing and encryption keys.
// It is public and overrides no real rule, so CI needs no private key.
const releaseCanary = "canary/release.rulepack"

type finding struct{ Title string }

// rejection names why the binary refused a pack without echoing its output.
func rejection(diagnostics []byte) error {
	for _, reason := range []string{"signature verification failed", "decryption failed", "expired", "not valid yet"} {
		if bytes.Contains(diagnostics, []byte(reason)) {
			return errors.New("rulepack_canary: " + reason)
		}
	}
	return errors.New("rulepack_canary: pack rejected")
}

// rulepack proves that the binary verifies and decrypts a pack with its pinned
// keys, and rejects it once either signature component changes. It returns the
// findings scanned with the pack applied.
func rulepack(binary, pack string) ([]finding, error) {
	pack, err := realPath(pack)
	if err != nil {
		return nil, err
	}
	envelope, err := object(pack)
	if err != nil {
		return nil, errors.New("rulepack_canary: missing or unreadable pack")
	}
	text, _ := envelope["signature"].(string)
	signature, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(signature) <= 4627 || len(signature) > 4766 || envelope["algorithm"] != "mldsa87-p521" || envelope["format"] != json.Number("3") {
		return nil, errors.New("rulepack_canary: not a signed mldsa87-p521 format 3 pack")
	}
	marker := base64.StdEncoding.EncodeToString([]byte("-----BEGIN PRIVATE KEY-----"))
	request := `{"files":[{"name":"sample.pem","content":"` + marker + `"}]}`
	scan := func(pack string) ([]byte, []byte, error) {
		return run(90*time.Second, request, pack, binary, "secrets")
	}
	out, diagnostics, err := scan(pack)
	if err != nil {
		return nil, rejection(diagnostics)
	}
	var results [][]finding
	if err := json.Unmarshal(out, &results); err != nil || len(results) != 1 || len(results[0]) == 0 {
		return nil, errors.New("rulepack_canary: unexpected scan result")
	}
	work, err := os.MkdirTemp("", "rulepack")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	for _, offset := range []int{0, len(signature) - 1} {
		signature[offset] ^= 1
		envelope["signature"] = base64.StdEncoding.EncodeToString(signature)
		tampered, err := json.Marshal(envelope)
		if err != nil {
			return nil, err
		}
		invalid := filepath.Join(work, "invalid")
		if err := os.WriteFile(invalid, tampered, 0600); err != nil {
			return nil, err
		}
		_, diagnostics, err := scan(invalid)
		if err == nil || !bytes.Contains(diagnostics, []byte("signature verification failed")) {
			return nil, errors.New("rulepack_canary: altered signature was not rejected")
		}
		signature[offset] ^= 1
	}
	return results[0], nil
}

// checkPackage inspects the unpacked binary in work.
func checkPackage(work, platform, arch, tag string) error {
	work, err := realPath(work)
	if err != nil {
		return err
	}
	name := "lafke-engine"
	if platform == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(work, name)
	data, err := os.ReadFile(binary)
	if err != nil {
		return err
	}
	encoded, ok := os.LookupEnv("RULEPACK_DECRYPTION_KEY")
	os.Unsetenv("RULEPACK_DECRYPTION_KEY")
	os.Unsetenv("RULEPACK_PUBLIC_KEY")
	key, err := base64.StdEncoding.DecodeString(encoded)
	if !ok || encoded == "" || err != nil {
		return errors.New("missing decryption key")
	}
	if bytes.Contains(data, []byte(encoded)) || bytes.Contains(data, key) {
		return errors.New("Unmasked key in binary")
	}
	if tag == "dev" {
		private, err := os.ReadFile(filepath.Join(work, "private"))
		if err != nil {
			return err
		}
		private = bytes.TrimSpace(private)
		seed, err := base64.StdEncoding.DecodeString(string(private))
		if err != nil || len(seed) != 98 {
			return errors.New("invalid signing key")
		}
		if bytes.Contains(data, private) || bytes.Contains(data, seed[:32]) || bytes.Contains(data, seed[32:]) {
			return errors.New("Signing key in binary")
		}
	}
	cargo := os.Getenv("CARGO_HOME")
	if cargo == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		cargo = filepath.Join(home, ".cargo")
	}
	paths := lowerASCII(bytes.ReplaceAll(data, []byte(`\`), []byte("/")))
	for _, root := range []string{"engine", cargo, work} {
		if root, err = realPath(root); err != nil {
			return err
		}
		prefix := strings.ToLower(filepath.ToSlash(root)) + "/"
		if bytes.Contains(paths, []byte(prefix)) || bytes.Contains(paths, utf16le(prefix)) {
			return errors.New("Host path in binary")
		}
	}
	fmt.Printf("Engine SHA-256 %x\n", sha256.Sum256(data))
	commit, err := revision()
	if err != nil {
		return err
	}
	version, _, err := run(0, "", "", binary, "version")
	if err != nil {
		return err
	}
	if err := metadata(version, tag, platform, arch, commit); err != nil {
		return err
	}
	fixture := filepath.Join(work, "fixture")
	if err := os.Mkdir(fixture, 0777); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(fixture, "sample.py"), []byte("import os\nos.system(input())\n"), 0666); err != nil {
		return err
	}
	request, err := json.Marshal(map[string]string{"root": fixture})
	if err != nil {
		return err
	}
	findings, _, err := run(90*time.Second, string(request), "", binary, "analyze")
	if err != nil {
		return err
	}
	if err := expectedFinding(findings); err != nil {
		return err
	}
	// Only a dev build may choose its pack. Every other version must open the canary.
	if tag != "dev" {
		_, err := rulepack(binary, releaseCanary)
		return err
	}
	applied, err := rulepack(binary, filepath.Join(work, "valid"))
	if err != nil {
		return err
	}
	if applied[0].Title != "QA override" {
		return errors.New("Signed rule was not applied")
	}
	return nil
}

type locked struct{ name, version, source, checksum string }

// readLock reads the package tables of a Cargo.lock. It fails on anything else.
func readLock(data string) ([]locked, error) {
	var packages []locked
	array := false
	scanner := bufio.NewScanner(strings.NewReader(data))
	for number := 1; scanner.Scan(); number++ {
		line := scanner.Text()
		invalid := fmt.Errorf("unreadable Cargo.lock line %d", number)
		switch {
		case array:
			array = line != "]"
		case line == "" || strings.HasPrefix(line, "#"):
		case line == "[[package]]":
			packages = append(packages, locked{})
		case line == "dependencies = [":
			array = true
		default:
			key, value, ok := strings.Cut(line, " = ")
			if !ok {
				return nil, invalid
			}
			if len(packages) == 0 {
				if key != "version" {
					return nil, invalid
				}
				continue
			}
			text, err := strconv.Unquote(value)
			if err != nil {
				return nil, invalid
			}
			current := &packages[len(packages)-1]
			field := map[string]*string{"name": &current.name, "version": &current.version,
				"source": &current.source, "checksum": &current.checksum}[key]
			if field == nil || *field != "" {
				return nil, invalid
			}
			*field = text
		}
	}
	if err := scanner.Err(); err != nil || array || len(packages) == 0 {
		return nil, errors.New("unreadable Cargo.lock")
	}
	return packages, nil
}

// checkSBOM compares the exported dependency inventory with the lockfile.
func checkSBOM(lockPath, path string) (int, error) {
	data, err := os.ReadFile(lockPath)
	if err != nil {
		return 0, err
	}
	all, err := readLock(strings.ReplaceAll(string(data), "\r\n", "\n"))
	if err != nil {
		return 0, err
	}
	var document struct {
		SPDXVersion string `json:"spdxVersion"`
		Packages    []struct {
			Name        string
			VersionInfo string `json:"versionInfo"`
			Annotations []struct{ Comment string }
			Checksums   []struct {
				Algorithm string
				Value     string `json:"checksumValue"`
			}
		}
	}
	inventory, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	if err := json.Unmarshal(inventory, &document); err != nil {
		return 0, err
	}
	dependencies := slices.DeleteFunc(all, func(p locked) bool { return p.source == "" })
	if document.SPDXVersion != "SPDX-2.3" || len(dependencies) != len(document.Packages) {
		return 0, errors.New("Unexpected SPDX version or package count")
	}
	index := map[[2]string]int{}
	for i, p := range document.Packages {
		index[[2]string{p.Name, p.VersionInfo}] = i
	}
	if len(index) != len(document.Packages) {
		return 0, errors.New("Ambiguous SPDX package identity")
	}
	for _, dependency := range dependencies {
		i, ok := index[[2]string{dependency.name, dependency.version}]
		if !ok {
			return 0, errors.New("missing SPDX package")
		}
		p := document.Packages[i]
		if strings.HasPrefix(dependency.source, "git+") {
			_, commit, found := strings.Cut(dependency.source, "#")
			if !found || !slices.ContainsFunc(p.Annotations, func(a struct{ Comment string }) bool {
				return a.Comment == "lafke:source.resolved="+commit
			}) {
				return 0, errors.New("SPDX Git revision mismatch")
			}
			continue
		}
		sum := ""
		for _, c := range p.Checksums {
			if c.Algorithm == "SHA256" {
				sum = c.Value
			}
		}
		if sum == "" || sum != dependency.checksum {
			return 0, errors.New("SPDX checksum mismatch")
		}
	}
	return len(document.Packages), nil
}

// A release must never select the legacy verifier through a stale secret.
func hybridPin(encoded string) error {
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	params := mldsa.MLDSA87()
	invalid := errors.New("release requires a valid mldsa87-p521 pin")
	n := params.PublicKeySize()
	if err != nil || len(raw) != n+133 {
		return invalid
	}
	if _, err = mldsa.NewPublicKey(params, raw[:n]); err != nil {
		return invalid
	}
	if _, err = ecdsa.ParseUncompressedPublicKey(elliptic.P521(), raw[n:]); err != nil {
		return invalid
	}
	return nil
}

func dispatch(args []string) error {
	switch {
	case len(args) == 1 && args[0] == "pin":
		return hybridPin(os.Getenv("RULEPACK_PUBLIC_KEY"))
	case len(args) == 5 && args[0] == "package":
		return checkPackage(args[1], args[2], args[3], args[4])
	case len(args) == 3 && args[0] == "canary":
		_, err := rulepack(args[1], args[2])
		return err
	case len(args) == 4 && args[0] == "audit":
		return auditPassed(args[1], args[2]+"/"+args[3])
	case len(args) == 2 && args[0] == "audit-failure":
		return auditFailure(args[1])
	case len(args) == 2 && args[0] == "sbom":
		count, err := checkSBOM(filepath.Join("engine", "Cargo.lock"), args[1])
		if err == nil {
			fmt.Printf("Verified %d locked dependencies\n", count)
		}
		return err
	}
	return errors.New("usage: check pin|package|canary|audit|audit-failure|sbom ARGS")
}

func main() {
	if err := dispatch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
