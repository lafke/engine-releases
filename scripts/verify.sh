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
  python3 -m zipfile -e "$archive" "$work"
else
  archive="$OUT_DIR/$name.tar.gz"
  tar -xzf "$archive" -C "$work"
fi
cmp engine/LICENSE "$work/LICENSE"
binary="$work/lafke-engine$ext"
sh scripts/check-runner.sh "$os" "$arch"
python3 scripts/check-package.py "$work" "$os" "$arch" "$version"

if [ "$os" = windows ]; then
  # The Engine audit reads UTF-8 Rust sources and invokes strings by name.
  export PYTHONUTF8=1
  if ! command -v strings >/dev/null 2>&1; then
    echo "Using the Windows strings fallback"
    export PATH="$PWD/scripts/windows:$PATH"
  fi
fi

# The verifier may quote private source literals on failure.
(cd engine && bash scripts/verify-release.sh "$binary" "$version") > "$work/audit.log" 2>&1 || {
  echo "Engine hardening check failed (exit $?)" >&2
  exit 1
}

unset RULEPACK_PUBLIC_KEY RULEPACK_DECRYPTION_KEY
(cd cli && go build -o "$work/lafke$ext" ./cmd/lafke)
if command -v cygpath >/dev/null 2>&1; then binary=$(cygpath -m "$binary"); fi
LAFKE_ENGINE="$binary" "$work/lafke$ext" engine info --format json > "$work/info.json"
python3 - "$work" "$binary" "$archive" "$version" <<'PYTHON'
import hashlib
import json
from pathlib import Path
import sys
import subprocess

info = json.loads((Path(sys.argv[1]) / "info.json").read_bytes())
digest = hashlib.sha256(Path(sys.argv[2]).read_bytes()).hexdigest()
if info["version"] != sys.argv[4] or info["protocol"] != 1 or info["sha256"] != digest:
    sys.exit("CLI selected the wrong engine")
print("CLI verified protocol 1 and binary SHA-256")
archive = Path(sys.argv[3])
checksum = hashlib.sha256(archive.read_bytes()).hexdigest()


def head(repo):
    return subprocess.check_output(["git", "-C", repo, "rev-parse", "HEAD"], text=True).strip()


revision = head("engine")
if info["build"]["revision"] != revision:
    sys.exit("CLI reported a different engine revision")
record = f"{sys.argv[4]} {revision} {head('cli')} {checksum}  {archive.name}\n"
Path(str(archive) + ".native").write_bytes(record.encode("ascii"))
PYTHON
