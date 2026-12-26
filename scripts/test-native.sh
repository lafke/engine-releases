#!/bin/sh
set -eu
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
reject() {
  if "$@" >/dev/null 2>&1; then echo "Unexpected success" >&2; exit 1; fi
}
reject env RUNNER_OS=Windows RUNNER_ARCH=X64 sh scripts/check-runner.sh windows arm64
reject env RUNNER_OS= RUNNER_ARCH= sh scripts/check-runner.sh linux amd64
for os in linux darwin windows; do
  ext=tar.gz
  if [ "$os" = windows ]; then ext=zip; fi
  for arch in amd64 arm64; do
    archive="lafke-engine_${os}_${arch}.$ext"
    echo sample > "$work/$archive"
    reject go run scripts/dist.go native "$work" v1.2.3 engine-sha cli-sha
    (cd "$work" && printf 'v1.2.3 engine-sha cli-sha %s\n' "$(sha256sum "$archive")" > "$archive.native")
  done
done
go run scripts/dist.go native "$work" v1.2.3 engine-sha cli-sha
reject go run scripts/dist.go native "$work" v1.2.4 engine-sha cli-sha
reject go run scripts/dist.go native "$work" v1.2.3 different cli-sha
reject go run scripts/dist.go native "$work" v1.2.3 engine-sha different
echo changed >> "$work/$archive"
reject go run scripts/dist.go native "$work" v1.2.3 engine-sha cli-sha
# Probe the tagged verification path with a stand-in engine.
mkdir "$work/engine"
git -C "$work/engine" init -q
git -C "$work/engine" -c user.name=test -c user.email=test@example.invalid commit -qm initial --allow-empty
cat > "$work/lafke-engine" <<'PROBE'
#!/bin/sh
case "$1" in
  version)
    printf '{"version":"v1.2.3","protocol":%s,"build":{"revision":"%s","dirty":false,"profile":"release","release_rulepacks":true,"research":false,"rulepack_tool":false,"os":"linux","arch":"x86_64"}}\n' "$PROTOCOL" "$(git -C engine rev-parse HEAD)" ;;
  analyze) cat >/dev/null; echo "$FINDINGS" ;;
  *) exit 1 ;;
esac
PROBE
chmod +x "$work/lafke-engine"
checker="$PWD/scripts/check-package.py"
cd "$work"
export RULEPACK_DECRYPTION_KEY PROTOCOL=1 FINDINGS='[]'
RULEPACK_DECRYPTION_KEY=$(openssl rand -base64 32)
reject python3 "$checker" . linux amd64 v1.2.3
rm -r fixture
export FINDINGS='[{"id":"sast:py/command-injection","location":{"file":"sample.py","line":2}}]'
reject env PROTOCOL=2 python3 "$checker" . linux amd64 v1.2.3
reject python3 "$checker" . linux amd64 v1.2.4
python3 "$checker" . linux amd64 v1.2.3
reject python3 "$checker" --audit absent linux amd64
echo '{}' > report
reject python3 "$checker" --audit report linux amd64
echo '{"status":"PASS","checks":{},"target":"linux/amd64"}' > report
reject python3 "$checker" --audit report linux amd64
cat > report <<'JSON'
{"schema_version":1,"status":"PASS","target":"linux/amd64","skipped":0,"violations":0,"checks":{"format":"PASS","debug_artifacts":"PASS","credential_material":"PASS","source_paths":"PASS","masked_literals":"PASS","api_surface":"PASS","metadata":"PASS","features":"PASS","development":"PASS","diagnostics":"PASS","inputs":"PASS","protocol":"PASS"}}
JSON
python3 "$checker" --audit report linux amd64
sed 's/,"protocol":"PASS"//' report > invalid
reject python3 "$checker" --audit invalid linux amd64
reject python3 "$checker" --audit report linux arm64
for state in SKIPPED ERROR FAIL UNSUPPORTED; do
  sed "s/\"features\":\"PASS\"/\"features\":\"$state\"/" report > invalid
  reject python3 "$checker" --audit invalid linux amd64
done
sed 's/"skipped":0/"skipped":false/' report > invalid
reject python3 "$checker" --audit invalid linux amd64

# A failed build may expose only known audit names and states.
diagnose() {
  if python3 "$checker" --audit-failure "$1" >diagnostic 2>&1; then exit 1; fi
  test "$(cat diagnostic)" = "$2"
}
diagnose absent 'Native package QA failed'
diagnose report 'Native package QA failed'
echo '{"checks":{"debug_artifacts":"ERROR","other":"FAIL","features":"dummy-sensitive","metadata":"SKIPPED"}}' > invalid
diagnose invalid 'release_audit: debug_artifacts ERROR'
echo 'dummy-sensitive' > invalid
diagnose invalid 'Native package QA failed'
