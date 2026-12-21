"""Check the packaged binary without printing key material or private source paths."""

import base64
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys

required = {"format", "debug_artifacts", "credential_material", "source_paths",
            "masked_literals", "api_surface", "metadata", "features",
            "development", "diagnostics", "inputs", "protocol"}

if sys.argv[1] == "--audit-failure":
    # Never echo a report, exception, or arbitrary key from the runner.
    try:
        checks = json.loads(Path(sys.argv[2]).read_bytes())["checks"]
        for key in sorted(required):
            state = checks.get(key)
            if state in ("ERROR", "FAIL", "UNSUPPORTED"):
                sys.exit(f"release_audit: {key} {state}")
    except (OSError, ValueError, KeyError, TypeError, AttributeError, RecursionError):
        pass
    sys.exit("Native package QA failed")

if sys.argv[1] == "--audit":
    report = json.loads(Path(sys.argv[2]).read_bytes())
    checks = report.get("checks", {})
    counts = {"schema_version": 1, "violations": 0, "skipped": 0}
    if (any(type(report.get(k)) is not int or report[k] != v for k, v in counts.items())
            or report.get("status") != "PASS"
            or report.get("target") != "/".join(sys.argv[3:])
            or not required <= checks.keys() or set(checks.values()) != {"PASS"}):
        sys.exit("release_audit: FAIL")
    sys.exit(0)

work = Path(sys.argv[1]).resolve()
platform, arch, tag = sys.argv[2:]
binary = work / ("lafke-engine.exe" if platform == "windows" else "lafke-engine")
data = binary.read_bytes()
encoded = os.environ.pop("RULEPACK_DECRYPTION_KEY").encode()
os.environ.pop("RULEPACK_PUBLIC_KEY", None)
if encoded in data or base64.b64decode(encoded) in data:
    sys.exit("Unmasked key in binary")

if tag == "dev":
    private = (work / "private").read_bytes().strip()
    if private in data or base64.b64decode(private)[:32] in data:
        sys.exit("Signing key in binary")

cargo = Path(os.environ.get("CARGO_HOME", Path.home() / ".cargo"))
paths = data.replace(b"\\", b"/").lower()
for root in (Path("engine").resolve(), cargo.resolve(), work):
    prefix = (root.as_posix().lower() + "/").encode()
    if prefix in paths or prefix.decode().encode("utf-16le") in paths:
        sys.exit("Host path in binary")

print("Engine SHA-256", hashlib.sha256(data).hexdigest())
revision = subprocess.check_output(["git", "-C", "engine", "rev-parse", "HEAD"], text=True).strip()
expected = dict(revision=revision, dirty=False, profile="release", release_rulepacks=True,
                research=False, rulepack_tool=False, os="macos" if platform == "darwin" else platform,
                arch="aarch64" if arch == "arm64" else "x86_64")
version = json.loads(subprocess.check_output([binary, "version"]))

if (type(version["protocol"]) is not int or version["protocol"] != 1 or version["version"] != tag
        or any(type(version["build"].get(k)) is not type(v) or version["build"][k] != v
               for k, v in expected.items())):
    sys.exit("Unexpected release metadata")

fixture = work / "fixture"
fixture.mkdir()
(fixture / "sample.py").write_text("import os\nos.system(input())\n", encoding="utf-8")
findings = json.loads(subprocess.check_output(
    [binary, "analyze"], input=json.dumps({"root": str(fixture)}).encode(), timeout=90))
if not any(f["id"] == "sast:py/command-injection" and
           f["location"]["file"] == "sample.py" and f["location"]["line"] == 2
           for f in findings):
    sys.exit("Missing expected SAST finding")

if tag != "dev":
    sys.exit(0)

marker = base64.b64encode(b"-----BEGIN PRIVATE KEY-----").decode()
request = json.dumps({"files": [{"name": "sample.pem", "content": marker}]})


def scan(pack):
    return subprocess.run([binary, "secrets"], input=request, text=True, capture_output=True,
                          env=dict(os.environ, LAFKE_RULEPACK=str(pack)))


valid = work / "valid"
result = scan(valid)
result.check_returncode()
if json.loads(result.stdout)[0][0]["title"] != "QA override":
    sys.exit("Signed rule was not applied")

envelope = json.loads(valid.read_bytes())
signature = bytearray(base64.b64decode(envelope["signature"]))
signature[0] ^= 1
envelope["signature"] = base64.b64encode(signature).decode()
invalid = work / "invalid"
invalid.write_text(json.dumps(envelope))
result = scan(invalid)
if result.returncode == 0 or "signature verification failed" not in result.stderr:
    sys.exit("Expected signature rejection")
