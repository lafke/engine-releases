import io
import tarfile
import tempfile
import unittest
import zipfile
from pathlib import Path

import subprocess


def setUpModule():
    global scratch, verifier
    scratch = tempfile.TemporaryDirectory()
    verifier = str(Path(scratch.name) / "archive")
    subprocess.run(["go", "build", "-o", verifier, "scripts/archive.go"], check=True)


def tearDownModule():
    scratch.cleanup()


def unpack(path, work, windows):
    platform = "windows" if windows else "linux"
    result = subprocess.run([verifier, "unpack", path, work, platform], capture_output=True)
    if result.returncode:
        if result.stderr.strip() != b"archive_contents: FAIL":
            raise AssertionError("unexpected verifier error")
        raise ValueError("archive_contents")


class ArchiveTests(unittest.TestCase):
    def test_crc_mismatch(self):
        for windows in (False, True):
            with self.subTest(windows=windows), tempfile.TemporaryDirectory() as tmp:
                path = Path(tmp) / "archive"
                if windows:
                    with zipfile.ZipFile(path, "w") as z:
                        z.writestr("LICENSE", b"fixture")
                        z.writestr("lafke-engine.exe", b"program")
                    path.write_bytes(path.read_bytes().replace(b"fixture", b"changed"))
                else:
                    with tarfile.open(path, "w:gz") as t:
                        for name in ("LICENSE", "lafke-engine"):
                            member = tarfile.TarInfo(name)
                            member.size = 2
                            t.addfile(member, io.BytesIO(b"ok"))
                    data = bytearray(path.read_bytes())
                    data[-8] ^= 1
                    path.write_bytes(data)
                with self.assertRaises(ValueError):
                    unpack(path, Path(tmp), windows)

    def test_links_are_not_members(self):
        for windows in (False, True):
            with self.subTest(windows=windows), tempfile.TemporaryDirectory() as tmp:
                path = Path(tmp) / "archive"
                if windows:
                    with zipfile.ZipFile(path, "w") as z:
                        link = zipfile.ZipInfo("LICENSE")
                        link.external_attr = 0o120777 << 16
                        z.writestr(link, b"target")
                        z.writestr("lafke-engine.exe", b"binary")
                else:
                    with tarfile.open(path, "w:gz") as t:
                        link = tarfile.TarInfo("LICENSE")
                        link.type = tarfile.SYMTYPE
                        link.linkname = "target"
                        t.addfile(link)
                        binary = tarfile.TarInfo("lafke-engine")
                        binary.size = 2
                        t.addfile(binary, io.BytesIO(b"ok"))
                with self.assertRaises(ValueError):
                    unpack(path, Path(tmp), windows)

    def test_members(self):
        for windows in (True, False):
            binary = "lafke-engine.exe" if windows else "lafke-engine"
            for extra in (None, "LICENSE", "tests/sample", "../escape", ".env", "debug.pdb"):
                with self.subTest(extra=extra), tempfile.TemporaryDirectory() as tmp:
                    path = Path(tmp) / "archive"
                    names = [binary, "LICENSE"] + ([extra] if extra else [])
                    if windows:
                        with zipfile.ZipFile(path, "w") as z:
                            for name in names:
                                z.writestr(name, b"ok")
                    else:
                        with tarfile.open(path, "w:gz") as t:
                            for name in names:
                                entry = tarfile.TarInfo(name)
                                entry.size = 2
                                t.addfile(entry, io.BytesIO(b"ok"))
                    if extra:
                        with self.assertRaises(ValueError):
                            unpack(path, Path(tmp), windows)
                        self.assertFalse((Path(tmp) / binary).exists())
                    else:
                        unpack(path, Path(tmp), windows)
                        self.assertEqual((Path(tmp) / binary).read_bytes(), b"ok")

    def test_truncated_gzip_trailer(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "archive"
            with tarfile.open(path, "w:gz") as archive:
                for name in ("LICENSE", "lafke-engine"):
                    member = tarfile.TarInfo(name)
                    member.size = 2
                    archive.addfile(member, io.BytesIO(b"ok"))
            path.write_bytes(path.read_bytes()[:-4])
            with self.assertRaises(ValueError):
                unpack(path, Path(tmp), False)

    def test_corruption(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "archive"
            for data in (b"", b"broken"):
                path.write_bytes(data)
                for windows in (True, False):
                    with self.assertRaises(ValueError):
                        unpack(path, Path(tmp), windows)


if __name__ == "__main__":
    unittest.main()
