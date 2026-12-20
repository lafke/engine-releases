"""Exercise draft checks offline without any repository access."""
import copy
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile


def check(draft, expected):
    result = subprocess.run([sys.executable, "scripts/check-assets.py", dist, "v1.2.3"],
                            input=json.dumps(draft), text=True, capture_output=True)
    if result.returncode != expected:
        sys.exit("Unexpected draft verification result")


with tempfile.TemporaryDirectory() as dist:
    release = {"draft": True, "tag_name": "v1.2.3", "assets": []}
    archives = [f"lafke-engine_{os}_{arch}." + ("zip" if os == "windows" else "tar.gz")
                for os in ("linux", "darwin", "windows") for arch in ("amd64", "arm64")]
    for name in archives + ["engine-manifest.json", "checksums.txt", "lafke-engine.spdx.json"]:
        data = name.encode()
        Path(dist, name).write_bytes(data)
        release["assets"].append(dict(name=name, state="uploaded",
                                      digest="sha256:" + hashlib.sha256(data).hexdigest()))
    check(release, 0)
    check(dict(release, draft=False), 1)
    check(dict(release, tag_name="v1.2.4"), 1)
    check(dict(release, assets=release["assets"][:-1]), 1)
    for key, value in [("digest", None), ("state", "open"), ("name", archives[3])]:
        changed = copy.deepcopy(release)
        changed["assets"][0][key] = value
        check(changed, 1)
    Path(dist, archives[0]).rename(Path(dist, "unexpected"))
    renamed = copy.deepcopy(release)
    renamed["assets"][0]["name"] = "unexpected"
    check(renamed, 1)
    Path(dist, "unexpected").rename(Path(dist, archives[0]))
    Path(dist, archives[0]).write_bytes(b"changed")
    check(release, 1)

with tempfile.TemporaryDirectory() as dist:
    for name in archives + [a + ".native" for a in archives] + ["lafke-engine.spdx.json"]:
        Path(dist, name).write_bytes(b"sample")
    command = [sys.executable, "scripts/check-assets.py", dist, "--intermediate"]
    subprocess.run(command, check=True)
    Path(dist, "canary.native").write_bytes(b"canary-content")
    result = subprocess.run(command, capture_output=True)
    if result.returncode == 0 or b"canary" in result.stdout + result.stderr:
        sys.exit("Unexpected intermediate asset verification result")
