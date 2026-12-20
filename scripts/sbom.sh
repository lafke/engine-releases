#!/bin/sh
# Run in a disposable checkout. The offline lock command writes into engine.
set -eu
cli=${1:?CLI executable}
out=${2:?output directory}
SOURCE_DATE_EPOCH=$(git -C engine log -1 --format=%ct)
export SOURCE_DATE_EPOCH
mkdir -p "$out"
"$cli" lock engine --offline --no-fail
"$cli" sbom export engine --spec spdx --offline > "$out/lafke-engine.spdx.json"
python3 scripts/check-sbom.py "$out/lafke-engine.spdx.json"
