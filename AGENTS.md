# AGENTS.md

Instructions for AI coding agents working in this repository. If a user's request
disagrees with this file, the user wins.

## Project

Public release repository for the Lafke analysis engine. The engine source is private
(`lafke/engine`), so this repository checks it out, builds every platform, attests
provenance and publishes the binaries. It carries no engine code. The `lafke` CLI
(https://github.com/lafke/lafke) installs from these releases with `lafke engine install`.

## Layout

- `.github/workflows/build.yml`: builds and smoke-tests every platform on pushes and pull
  requests, with version `dev`. Nothing is published.
- `.github/workflows/release.yml`: builds from a `lafke/engine` tag, creates a draft release
  with every asset, attests the binaries and publishes only after all attestations succeed.
  Triggered by `repository_dispatch` (`engine-release`) from `lafke/engine`, or by
  `workflow_dispatch` with a tag.
- `scripts/package.sh <goos> <goarch> <version>`: builds one platform from the engine crate with its `scripts/build-release.sh` and writes the archive. The matrix in both workflows names the native runner and Rust target of each platform.
- `go run scripts/dist.go manifest`: writes `engine-manifest.json` (version, protocol, checksums).
- `canary/release.rulepack`: public pack sealed offline with the release keys. Release
  fails unless each candidate opens it. Never put a real rule or a private key there.
- `README.md`: what a release contains and how to verify a download.

## Rules

- This repository is public. Never commit or print a secret, token or key. The workflows use
  `ENGINE_ACCESS_TOKEN`, `RULEPACK_PUBLIC_KEY` and `RULEPACK_DECRYPTION_KEY`; keep their
  values out of logs, and do not add `set -x` or `echo` of them.
- Pin every third-party action by commit SHA with a version comment, as the workflows do.
- Keep `permissions` minimal: `contents: read` by default, and `id-token: write` and
  `attestations: write` only on the attest job.
- The release must stay draft until every attestation has succeeded, so `/releases/latest`
  never points at an unattested release. Do not reorder that.
- Release tags are engine versions (`vX.Y.Z`) and must point at the current `main` commit of
  `lafke/engine`. They are independent of the CLI's tags. Never move or reuse a published tag.
- Code, comments, commit messages, and everything published to GitHub are in English.
- Every commit message follows Conventional Commits, is all lowercase, and is 30 to 55
  characters long, counting the whole subject line (e.g. `ci(release): attest the sbom before publishing`). A commit has a
  subject line only: no body. Check the length before committing: `printf '%s' "<subject>" | wc -c`
  must print 30 to 55.

## Development scripts

Use Go and prefer its standard library for new development, build, test, evaluation,
audit and release tools. Keep complex logic in Go. Run gofmt, go vet and go test.
Use POSIX sh for public installers and bootstrap steps before Go is available.
Limit Bash to host-specific operations or features POSIX sh cannot provide.
Keep shell launchers thin. Do not add Python scripts, or Python inside shell scripts and workflows.
Avoid other languages for development tools.
Reserve Rust for the engine, reasoning and Rust-specific verification. Product code,
its tests and runtime-specific probes keep their native language. Document the
reason and scope of any exception. Keep existing release and security checks intact.
