import io
import tarfile
import tempfile
import unittest
import zipfile
from pathlib import Path

from archive import unpack


class ArchiveTests(unittest.TestCase):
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
            with self.assertRaises((EOFError, OSError, tarfile.ReadError)):
                unpack(path, Path(tmp), False)

    def test_corruption(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "archive"
            for data in (b"", b"broken"):
                path.write_bytes(data)
                for windows in (True, False):
                    with self.assertRaises((tarfile.ReadError, zipfile.BadZipFile)):
                        unpack(path, Path(tmp), windows)


if __name__ == "__main__":
    unittest.main()
