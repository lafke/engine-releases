#!/bin/sh
# Inspect the actual archive before it can leave the build runner.
set -eu
os=${1:?os}
arch=${2:?arch}
version=${3:?version}
OUT_DIR=${OUT_DIR:-dist}
work=${4:-}
if [ -z "$work" ]; then
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
fi
ext=
if [ "$os" = windows ]; then ext=.exe; fi
name="lafke-engine_${os}_${arch}"
if [ "$os" = windows ]; then
  archive="$OUT_DIR/$name.zip"
else
  archive="$OUT_DIR/$name.tar.gz"
fi
env -u RULEPACK_PUBLIC_KEY -u RULEPACK_DECRYPTION_KEY go run scripts/archive.go unpack "$archive" "$work" "$os"
cmp engine/LICENSE "$work/LICENSE"
binary="$work/lafke-engine$ext"
sh scripts/check-runner.sh "$os" "$arch"
env -u RULEPACK_PUBLIC_KEY -u RULEPACK_DECRYPTION_KEY go build -o "$work/check$ext" scripts/check.go
audit=${QA_AUDIT:-"$work/audit.json"}
bash engine/scripts/verify-release.sh "$binary" "$version" "$os/$arch" > "$audit"
"$work/check$ext" audit "$audit" "$os" "$arch"
"$work/check$ext" package "$work" "$os" "$arch" "$version"

unset RULEPACK_PUBLIC_KEY RULEPACK_DECRYPTION_KEY
(cd cli && go build -o "$work/lafke$ext" ./cmd/lafke)
if command -v cygpath >/dev/null 2>&1; then binary=$(cygpath -m "$binary"); fi
LAFKE_ENGINE="$binary" "$work/lafke$ext" engine info --format json > "$work/info.json"
engine_rev=$(git -C engine rev-parse HEAD)
cli_rev=$(git -C cli rev-parse HEAD)
go run scripts/dist.go receipt "$work/info.json" "$binary" "$archive" "$version" "$engine_rev" "$cli_rev"
