import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from privacy import check, check_source, local_terms


class PrivacyTests(unittest.TestCase):
    def test_license_file_in_manifest(self):
        check("SHA256SUMS", b"0000  licenses/example.org/module" + b"@v1.2.3.txt\n", set())

    def test_reject_without_printing_values(self):
        sample = "synthetic" + "123456"
        for value in ["wx" + "a" * 16, "--token=" + sample, "Bearer " + sample,
                      json.dumps({"access_token": sample}), "C:" + "\\Users\\demo\\dev",
                      "/home" + "/sample/file", "138" + "0" * 8, "user" + "@sample.org"]:
            with self.assertRaises(ValueError) as error:
                check("file.txt", value.encode(), set())
            self.assertNotIn(value, str(error.exception))
            self.assertNotIn(sample, str(error.exception))

    def test_sample_config(self):
        check("project.config.json", b'{"appid":""}', set())
        for name in ["project.config.json", "project.private.config.json"]:
            with self.assertRaises(ValueError):
                check(name, b'{"appid":"demo"}', set())

    def test_local_project_terms(self):
        with TemporaryDirectory() as tmp:
            root = Path(tmp)
            folder = root / ".local"
            folder.mkdir()
            marker = "SampleIdentity"
            (folder / "private-terms.txt").write_text(marker, encoding="utf8")
            (folder / "evidence.json").write_text(marker)
            terms = local_terms(root)
            self.assertEqual(check_source(root, terms), 0)
            (root / "README.md").write_text(marker.swapcase())
            with self.assertRaises(ValueError):
                check_source(root, terms)
            for encoding in ("utf8", "utf-16le"):
                with self.assertRaises(ValueError):
                    check("app.exe", b"\x00" + marker.encode(encoding), terms, binary=True)
            with self.assertRaises(ValueError):
                check("demo.json", br'"\u0053ampleIdentity"', terms)
            with self.assertRaises(ValueError):
                check(marker + ".md", b"", terms)
