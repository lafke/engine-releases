#!/bin/sh
# Each verifier records the archive digest only after the final CLI check.
set -eu
cd "${1:?distribution directory}"
tag=${2:?tag}
engine=${3:?engine revision}
cli=${4:?cli revision}
for os in linux darwin windows; do
  ext=tar.gz
  if [ "$os" = windows ]; then ext=zip; fi
  for arch in amd64 arm64; do
    archive="lafke-engine_${os}_${arch}.$ext"
    test -s "$archive"
    checksum=$(sha256sum "$archive")
    printf "%s %s %s %s\n" "$tag" "$engine" "$cli" "$checksum" | cmp - "$archive.native"
  done
done
