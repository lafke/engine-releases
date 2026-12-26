#!/bin/sh
# Exercise the release packager with disposable keys. Keep everything runner-local.
set -eu
os=${1:?os}
arch=${2:?arch}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export OUT_DIR="$work/dist"
ext=
if [ "$os" = windows ]; then ext=.exe; fi

(cd engine && cargo build --locked --features rulepack-tool)
tool="engine/target/debug/lafke-engine$ext"
"$tool" rulepack generate -private "$work/private" -public "$work/public" -encryption "$work/key"
cat > "$work/rules.json" <<'JSON'
{"schema":1,"id":"qa","version":"1.0.0","expires_at":"2100-01-01T00:00:00Z",
 "rules":{"sast:*/private-key":{"title":"QA override"}}}
JSON
"$tool" rulepack seal -input "$work/rules.json" -output "$work/valid" \
  -private "$work/private" -encryption "$work/key"
RULEPACK_PUBLIC_KEY=$(cat "$work/public")
RULEPACK_DECRYPTION_KEY=$(cat "$work/key")
export RULEPACK_PUBLIC_KEY RULEPACK_DECRYPTION_KEY
sh scripts/package.sh "$os" "$arch" dev

sh scripts/verify.sh "$os" "$arch" dev "$work"

# Release generates its SBOM in a dedicated checkout. Keep this tree clean.
if [ "$os/$arch" = linux/amd64 ] && [ "${3:-}" != --no-sbom ]; then
  unset RULEPACK_PUBLIC_KEY RULEPACK_DECRYPTION_KEY
  sh scripts/sbom.sh "$work/lafke" "$OUT_DIR"
  go run scripts/dist.go manifest "$OUT_DIR" dev 1
  (cd "$OUT_DIR" && jq -er '.archives | to_entries[] | "\(.value)  \(.key)"' engine-manifest.json | sha256sum --check)
fi
