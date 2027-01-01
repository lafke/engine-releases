# Lafke engine releases

Prebuilt `lafke-engine` executables for the [Lafke](https://github.com/lafke/lafke)
CLI. The engine does the source-code analysis behind `lafke sast`, `security` and
related commands.

The engine source is not public. Every executable published here is built by this
repository's workflows and carries a GitHub build provenance attestation,
so you can check where it came from before you run it.

## Install

You normally do not download anything from this page. The Lafke installer and the CLI
do it for you:

```sh
lafke engine install      # newest engine that works with your lafke
lafke engine update       # install a newer one and remove the old ones
lafke engine status       # show which engine lafke uses
```

`lafke engine install` picks the newest release whose protocol your `lafke`
speaks, checks its SHA-256 and its attestation, and keeps it in your user cache. The
verification needs the [GitHub CLI](https://cli.github.com) (`gh`); pass
`--skip-attestation` to install without it. Set `LAFKE_ENGINE_VERSION` to pin a
version, or `LAFKE_ENGINE` to use an executable at another path.

## What a release contains

| File | Description |
| --- | --- |
| `lafke-engine_<os>_<arch>.tar.gz` / `.zip` | the executable for Linux, macOS (`tar.gz`) or Windows (`zip`), on amd64 and arm64 |
| `engine-manifest.json` | engine version, protocol version and the SHA-256 of every archive |
| `checksums.txt` | SHA-256 of every file in the release |
| `lafke-engine.spdx.json` | SPDX software bill of materials of the engine |

Release tags are engine versions (`v1.2.3`). They are independent of the CLI's versions;
the protocol version in the manifest decides which CLI can use which engine.

The Release workflow accepts a lightweight version tag on the current Engine
`main` commit. It checks out that commit by SHA for every archive and the SBOM.

The SPDX 2.3 document covers the external dependencies in the Engine Cargo
lockfile, including build, development and platform-specific dependencies.
The workflow checks package names and versions, registry checksums and Git
revisions. A single inventory covers all platforms. It does not identify which
dependencies the linker included in each binary.

## Check a build without publishing

Run **Actions → Build → Run workflow** on `main`, or use the GitHub CLI.

```sh
gh workflow run build.yml --repo lafke/engine-releases --ref main
```

Build resolves the Engine and CLI main commits once for all jobs. It uses
disposable rulepack keys and version `dev`. It creates no tags, releases,
attestations or downloadable packages. Check the revisions in the job logs
before using a run as evidence for a candidate.

Build and Release run each archive on a matching native runner for Linux,
macOS and Windows on amd64 and arm64. Both check host paths, key exposure,
startup, version, protocol, build features, hardening, CLI selection by digest
and a Python command injection finding. Build also tests signed overrides and
signature rejection. Linux amd64 exercises SPDX export and manifest generation.

Release pins one CLI revision for all jobs. It repeats disposable-key QA on the
tagged source before building with release keys. Each successful package check
records the tag, engine and CLI commits, archive name and SHA-256. The draft
job requires all six matching records and removes
them before publication. A cross-build or emulated run cannot replace a native job.
Build and audit logs stay on the runner. Run `sh scripts/test-native.sh` on Linux
to exercise the gate without private sources or release keys.

Only **Release** publishes. It requires all six archive checksums before
creating a draft and both provenance and SBOM attestations before publication.
The workflow checks the checksum file digest again before attestation and
publication. It compares all nine draft assets against the verified files by
name, upload state and SHA-256 before publishing the same draft by ID. Missing
GitHub asset digests block publication. Run `go test scripts/dist*.go`
to test this comparison offline.

## Verify a download

Download an archive from the [releases page](https://github.com/lafke/engine-releases/releases),
then:

```sh
# 1. the checksum matches the one in the release
grep ' lafke-engine_linux_amd64.tar.gz$' checksums.txt | sha256sum --check

# 2. the archive was built by this repository's workflow
gh attestation verify lafke-engine_linux_amd64.tar.gz --repo lafke/engine-releases

# 3. the executable inside carries its own attestation
tar -xzf lafke-engine_linux_amd64.tar.gz
gh attestation verify lafke-engine --repo lafke/engine-releases

# 4. verify the SPDX attestation for the executable
gh attestation verify lafke-engine --repo lafke/engine-releases \
  --signer-workflow lafke/engine-releases/.github/workflows/release.yml \
  --predicate-type https://spdx.dev/Document/v2.3
```

On macOS use `shasum -a 256 --check` in place of `sha256sum --check`.

## Reporting problems

Report a vulnerability as described in the
[Lafke security policy](https://github.com/lafke/lafke/blob/main/SECURITY.md).
For bugs or questions about analysis results, open an issue in the
[lafke/lafke](https://github.com/lafke/lafke/issues) repository.

Native verification checks the complete archive member list before extraction.
Only a regular executable and LICENSE are accepted. A missing or incomplete
Engine audit report blocks the native receipt. Run `go test scripts/archive*.go`,
`go test scripts/check*.go` and `sh scripts/test-native.sh` to exercise rejection
paths locally.

Build archives and native receipts travel together. The SPDX inventory travels
separately. The draft job removes receipts and checks all nine names before
creating the draft. Workflow artifacts expire after two days. Published GitHub
Release assets retain their existing lifetime.

To require this repository's release workflow as the signer, use a version of
GitHub CLI with `--signer-workflow` support. Apply the same policy to the
manifest, archive and extracted executable. For example, run

```sh
gh attestation verify engine-manifest.json --repo lafke/engine-releases \
  --signer-workflow lafke/engine-releases/.github/workflows/release.yml
```

If verification fails, stop and inspect the signer and CLI version. A change to
a reusable signing workflow requires a new identity review.

Native package QA requires a complete audit of the executable, build inputs,
diagnostics, development metadata and protocol. Missing or unsupported checks
block publication. Update the verifier together with the producing engine.

The archive and distribution tools use Go 1.26 or newer. Run
`go test scripts/archive*.go` for native archive round trips. The tests also
reject damaged trailers, duplicates and links, and read archives made by the
system `tar` on Linux. The POSIX packaging entry point passes host-specific
build settings to Cargo and clears release keys before the archive tool runs.
`scripts/check.go` checks the audit report, the packaged binary and the SBOM.

After the native CLI probe, `go run scripts/dist.go receipt` checks the selected
version, protocol, binary digest and engine revision. It records both checkout
revisions and the archive digest. Run `go test scripts/dist*.go` to check these
fields and the draft asset checks.

## Rulepack compatibility

The native QA job generates a disposable mldsa87-p521 key pair and tests the
packaged executable with a valid format 3 pack. It changes each signature
component independently and requires both altered packs to fail. Release
packaging requires a hybrid public key. Existing format 2 packs need a
matching legacy engine. GitHub provenance still covers the distributed assets.

Release also opens `canary/release.rulepack` with every release candidate,
built with the release keys. The pack is sealed offline with the release signer
and AES key, so CI holds no private key. The candidate must verify and decrypt
it and reject either altered signature component. Otherwise the package job
prints a `rulepack_canary:` reason and no draft is created. Build seals
disposable canaries and requires a wrong signer and a wrong AES key to fail on
each of the six native runners.

The canary must be sealed again when either key changes. Its only rule matches
no finding. The repository does not include a canary until the release key
holder commits one, and Release fails until then.
