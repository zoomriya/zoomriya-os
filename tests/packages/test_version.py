"""ZOOMRIYA OS's version: one number, written in one file."""

import re
import unittest
from pathlib import Path

PACKAGES = Path(__file__).resolve().parents[2] / "packages"


class Version(unittest.TestCase):
    def test_it_is_written_once(self) -> None:
        text = (PACKAGES / "zoomriya-base/usr/share/zoomriya-base/os-release.in").read_text()
        said = dict(re.findall(r'^(\w+)="?([^"\n]*)"?$', text, re.M))
        version = said["VERSION_ID"]
        self.assertRegex(version, r"^\d+\.\d+\.\d+$")
        self.assertEqual(said["VERSION"], version)
        self.assertEqual(said["PRETTY_NAME"], f"ZOOMRIYA OS {version}")
        # Written once: the build puts it in (scripts/build-packages.sh).
        for control in PACKAGES.glob("*/DEBIAN/control"):
            with self.subTest(control.parts[-3]):
                self.assertIn("\nVersion: @VERSION@\n", control.read_text())


if __name__ == "__main__":
    unittest.main()
