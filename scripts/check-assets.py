"""Compare the exact GitHub draft asset set with the verified release directory."""
import hashlib
import json
from pathlib import Path
import sys

dist, tag = sys.argv[1:]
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
