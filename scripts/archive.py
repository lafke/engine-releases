"""Validate every member before writing either file to the native QA directory."""
from pathlib import Path
import shutil
import stat
import sys
import tarfile
import zipfile


def unpack(path, work, windows):
    binary = "lafke-engine.exe" if windows else "lafke-engine"
    with (zipfile.ZipFile(path) if windows else tarfile.open(path, "r:gz")) as archive:
        if windows:
            members = archive.infolist()
            names = [m.orig_filename for m in members]
            regular = all(stat.S_IFMT(m.external_attr >> 16) in (0, stat.S_IFREG)
                          and m.file_size > 0 for m in members)
            reader = archive.open
        else:
            members = archive.getmembers()
            names = [m.name for m in members]
            regular = all(m.isreg() and m.size > 0 for m in members)
            # tarfile stops at the first end marker. Read through the gzip
            # trailer to check its CRC and reject appended non-padding bytes.
            archive.fileobj.seek(archive.offset)
            padding = 0
            while block := archive.fileobj.read(65536):
                if block.strip(b"\0"):
                    raise ValueError("archive_trailer")
                padding += len(block)
            if padding < 1024:
                raise ValueError("archive_trailer")
            reader = archive.extractfile
        if not regular or sorted(names) != ["LICENSE", binary]:
            raise ValueError("archive_contents")
        for name in names:
            with reader(name) as source, (work / name).open("xb") as dest:
                shutil.copyfileobj(source, dest)
        if not windows:
            (work / binary).chmod(archive.getmember(binary).mode & 0o755)


if __name__ == "__main__":
    try:
        unpack(Path(sys.argv[1]), Path(sys.argv[2]), sys.argv[3] == "windows")
    except (ValueError, OSError, tarfile.TarError, zipfile.BadZipFile, EOFError):
        sys.exit("archive_contents: FAIL")
