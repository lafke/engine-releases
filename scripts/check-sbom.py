"""Verify the dependency inventory exported from the engine lockfile."""

import json
from pathlib import Path
import sys
import tomllib

locked = tomllib.loads(Path("engine/Cargo.lock").read_text())["package"]
document = json.loads(Path(sys.argv[1]).read_bytes())
packages = document["packages"]
index = {(p["name"], p["versionInfo"]): p for p in packages}
dependencies = [p for p in locked if "source" in p]
if document["spdxVersion"] != "SPDX-2.3" or len(dependencies) != len(packages):
    sys.exit("Unexpected SPDX version or package count")
if len(index) != len(packages):
    sys.exit("Ambiguous SPDX package identity")

for dep in dependencies:
    package = index[dep["name"], dep["version"]]
    if dep["source"].startswith("git+"):
        revision = dep["source"].split("#")[1]
        comments = {a["comment"] for a in package["annotations"]}
        if f"lafke:source.resolved={revision}" not in comments:
            sys.exit("SPDX Git revision mismatch")
    else:
        checksums = {c["algorithm"]: c["checksumValue"] for c in package["checksums"]}
        if checksums["SHA256"] != dep["checksum"]:
            sys.exit("SPDX checksum mismatch")
print(f"Verified {len(packages)} locked dependencies")
