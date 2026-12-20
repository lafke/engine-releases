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
  python3 -m zipfile -e "$OUT_DIR/$name.zip" "$work"
else
  tar -xzf "$OUT_DIR/$name.tar.gz" -C "$work"
fi
cmp engine/LICENSE "$work/LICENSE"
binary="$work/lafke-engine$ext"
export CROSS_ONLY=0
if [ "$os" = windows ] && [ "$arch" = arm64 ] && [ "${RUNNER_ARCH:-}" = X64 ]; then
  export CROSS_ONLY=1
fi
python3 scripts/check-package.py "$work" "$os" "$arch" "$version"
if [ "${CROSS_ONLY:-}" = 1 ]; then
  echo "Windows arm64 cross-build only. Runtime checks skipped."
  exit 0
fi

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

if [ "$version" = dev ]; then
  unset RULEPACK_PUBLIC_KEY RULEPACK_DECRYPTION_KEY
  (cd cli && go build -o "$work/lafke$ext" ./cmd/lafke)
  if command -v cygpath >/dev/null 2>&1; then binary=$(cygpath -m "$binary"); fi
  LAFKE_ENGINE="$binary" "$work/lafke$ext" engine info --format json > "$work/info.json"
  python3 - "$work" "$binary" <<'PYTHON'
import hashlib
import json
from pathlib import Path
import sys

info = json.loads((Path(sys.argv[1]) / "info.json").read_bytes())
digest = hashlib.sha256(Path(sys.argv[2]).read_bytes()).hexdigest()
if info["protocol"] != 1 or info["sha256"] != digest:
    sys.exit("CLI selected the wrong engine")
print("CLI verified protocol 1 and binary SHA-256")
PYTHON
fi
