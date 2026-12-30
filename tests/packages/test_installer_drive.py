"""The installer erases only the very drive the person chose."""

from __future__ import annotations

import copy
import sys
import time
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "packages/zoomriya-installer/usr/lib/zoomriya-installer"))

from zoomriya_installer.disks import GB, from_lsblk  # noqa: E402
from zoomriya_installer.server import Installer  # noqa: E402


def drive(serial: str, size: int = 500 * GB) -> dict[str, object]:
    return {"name": "sda", "path": "/dev/sda", "type": "disk", "size": size, "model": "SSD", "serial": serial}


class Backend:
    def __init__(self) -> None:
        self.tree = {"blockdevices": [drive("A1")]}
        self.erased: list[str] = []

    def list_disks(self):  # noqa: ANN201
        return from_lsblk(copy.deepcopy(self.tree))

    def install(self, disk: str, _progress: object) -> None:
        self.erased.append(disk)

    def online(self) -> bool:
        return True


class ChosenDrive(unittest.TestCase):
    def test_another_drive_with_the_same_name_is_left_alone(self) -> None:
        backend = Backend()
        chosen = backend.list_disks()[0].identity
        installer = Installer(backend)
        backend.tree = {"blockdevices": [drive("B2")]}
        self.assertTrue(installer.start(chosen))
        self.assertEqual(backend.erased, [])

    def test_the_chosen_drive_is_erased(self) -> None:
        backend = Backend()
        installer = Installer(backend)
        self.assertEqual(installer.start(backend.list_disks()[0].identity), "")
        for _ in range(100):
            if installer.install["done"]:
                break
            time.sleep(0.01)
        self.assertEqual(backend.erased, ["/dev/sda"])


if __name__ == "__main__":
    unittest.main()
