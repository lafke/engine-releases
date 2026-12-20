"""Compare the exact GitHub draft asset set with the verified release directory."""
import hashlib
import json
from pathlib import Path
import sys

dist, tag = sys.argv[1:]
archives = {f"lafke-engine_{os}_{arch}." + ("zip" if os == "windows" else "tar.gz")
            for os in ("linux", "darwin", "windows") for arch in ("amd64", "arm64")}
expected = archives | {"checksums.txt", "engine-manifest.json", "lafke-engine.spdx.json"}
if tag == "--intermediate":
    expected = archives | {a + ".native" for a in archives} | {"lafke-engine.spdx.json"}
entries = list(Path(dist).iterdir())
if {p.name for p in entries} != expected or any(
        p.is_symlink() or not p.is_file() or not p.stat().st_size for p in entries):
    sys.exit("Unexpected distribution contents")
if tag in ("--local", "--intermediate"):
    sys.exit(0)
release = json.load(sys.stdin)
if release["draft"] is not True or release["tag_name"] != tag:
    sys.exit("Expected a draft with the verified tag")

files = {p.name: "sha256:" + hashlib.sha256(p.read_bytes()).hexdigest()
         for p in Path(dist).iterdir()}
assets = release["assets"]
if (len(files) != 9 or len(assets) != len(files)
        or any(a["state"] != "uploaded" for a in assets)
        or {a["name"]: a["digest"] for a in assets} != files):
    sys.exit("Draft assets differ from the verified files")
