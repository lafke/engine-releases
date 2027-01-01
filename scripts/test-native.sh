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
  secrets)
    cat >/dev/null
    if [ -n "${REFUSE:-}" ]; then echo "$REFUSE" >&2; exit 1; fi
    if [ -z "${IGNORE_PACK:-}" ] && ! cmp -s "$LAFKE_RULEPACK" canary/release.rulepack; then
      echo 'signature verification failed' >&2
      exit 1
    fi
    echo '[[{"title":"Private key"}]]' ;;
  *) exit 1 ;;
esac
PROBE
chmod +x "$work/lafke-engine"
checker="$work/check"
go build -o "$checker" scripts/check.go
cd "$work"
export RULEPACK_DECRYPTION_KEY PROTOCOL=1 FINDINGS='[]'
RULEPACK_DECRYPTION_KEY=$(openssl rand -base64 32)
reject "$checker" package . linux amd64 v1.2.3
rm -r fixture
export FINDINGS='[{"id":"sast:py/command-injection","location":{"file":"sample.py","line":2}}]'
reject env PROTOCOL=2 "$checker" package . linux amd64 v1.2.3
reject "$checker" package . linux amd64 v1.2.4
# A release version must open the canary, and say why when it cannot.
rm -rf fixture
if "$checker" package . linux amd64 v1.2.3 >/dev/null 2>why; then exit 1; fi
grep -qx 'rulepack_canary: missing or unreadable pack' why
mkdir canary
printf '{"format":3,"algorithm":"mldsa87-p521","signature":"%s"}' \
  "$(head -c 4700 /dev/zero | base64 | tr -d '\n')" > canary/release.rulepack
rm -rf fixture
"$checker" package . linux amd64 v1.2.3
for reason in 'signature verification failed' 'decryption failed' expired; do
  rm -rf fixture
  if REFUSE=$reason "$checker" package . linux amd64 v1.2.3 >/dev/null 2>why; then exit 1; fi
  grep -qx "rulepack_canary: $reason" why
done
rm -rf fixture
if IGNORE_PACK=1 "$checker" package . linux amd64 v1.2.3 >/dev/null 2>why; then exit 1; fi
grep -qx 'rulepack_canary: altered signature was not rejected' why
sed 's/"format":3/"format":2/' canary/release.rulepack > legacy
mv legacy canary/release.rulepack
rm -rf fixture
if "$checker" package . linux amd64 v1.2.3 >/dev/null 2>why; then exit 1; fi
grep -qx 'rulepack_canary: not a signed mldsa87-p521 format 3 pack' why
reject "$checker" audit absent linux amd64
echo '{}' > report
reject "$checker" audit report linux amd64
echo '{"status":"PASS","checks":{},"target":"linux/amd64"}' > report
reject "$checker" audit report linux amd64
cat > report <<'JSON'
{"schema_version":1,"status":"PASS","target":"linux/amd64","skipped":0,"violations":0,"checks":{"format":"PASS","debug_artifacts":"PASS","credential_material":"PASS","source_paths":"PASS","masked_literals":"PASS","api_surface":"PASS","metadata":"PASS","features":"PASS","development":"PASS","diagnostics":"PASS","inputs":"PASS","protocol":"PASS"}}
JSON
"$checker" audit report linux amd64
sed 's/,"protocol":"PASS"//' report > invalid
reject "$checker" audit invalid linux amd64
reject "$checker" audit report linux arm64
for state in SKIPPED ERROR FAIL UNSUPPORTED; do
  sed "s/\"features\":\"PASS\"/\"features\":\"$state\"/" report > invalid
  reject "$checker" audit invalid linux amd64
done
sed 's/"skipped":0/"skipped":false/' report > invalid
reject "$checker" audit invalid linux amd64

# A failed build may expose only known audit names and states.
diagnose() {
  if "$checker" audit-failure "$1" >diagnostic 2>&1; then exit 1; fi
  test "$(cat diagnostic)" = "$2"
}
diagnose absent 'Native package QA failed'
diagnose report 'Native package QA failed'
echo '{"checks":{"debug_artifacts":"ERROR","other":"FAIL","features":"dummy-sensitive","metadata":"SKIPPED"}}' > invalid
diagnose invalid 'release_audit: debug_artifacts ERROR'
echo 'dummy-sensitive' > invalid
diagnose invalid 'Native package QA failed'
