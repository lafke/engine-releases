#!/bin/sh
# Require the actual runner and toolchains to match the archive.
set -eu
case "${RUNNER_OS:-}/${RUNNER_ARCH:-}" in
  Linux/X64) native=linux/amd64 ;;
  Linux/ARM64) native=linux/arm64 ;;
  macOS/X64) native=darwin/amd64 ;;
  macOS/ARM64) native=darwin/arm64 ;;
  Windows/X64) native=windows/amd64 ;;
  Windows/ARM64) native=windows/arm64 ;;
  *) echo "Missing or unsupported runner identity" >&2; exit 1 ;;
esac
if [ "$native" != "$1/$2" ] || [ "$(go env GOHOSTOS)/$(go env GOHOSTARCH)" != "$native" ]; then
  echo "Native runner and CLI toolchain required for $1/$2" >&2
  exit 1
fi
