"""The box's name stays the same on every install (design §5): set-hostname
takes it from the hardware and never from a board maker's placeholder.

    python3 -m unittest discover -s tests/packages
"""

import hashlib
import os
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "packages/zoomriya-base/usr/lib/zoomriya-base/set-hostname"

PLACEHOLDERS = [
    "", " ", "0", "None", "N/A", "Default string", "Default String", "To Be Filled By O.E.M.",
    "To be filled by O.E.M.", "System Serial Number", "Chassis Serial Number", "Not Applicable",
    "Not Specified", "Unknown", "OEM", "123456789", "xxxxxxxx", "0000000000", "FFFFFFFF",
    "00000000-0000-0000-0000-000000000000", "ffffffff-ffff-ffff-ffff-ffffffffffff",
    "03000200-0400-0500-0006-000700080009", "Base Board Serial Number",
]


def name_of(identifier: str) -> str:
    return "zoomriya-" + hashlib.sha256(identifier.encode()).hexdigest()[:4]


class Box:
    """A made-up /sys: DMI values and network cards."""

    def __init__(self, root: Path):
        self.root = root
        (root / "class/dmi/id").mkdir(parents=True)
        (root / "class/net").mkdir(parents=True)

    def dmi(self, **values: str) -> "Box":
        for key, value in values.items():
            (self.root / "class/dmi/id" / key).write_text(value + "\n")
        return self

    def nic(self, name: str, place: str, address: str, wifi: bool = False, assigned: int = 0) -> "Box":
        device = self.root / "devices" / place
        device.mkdir(parents=True)
        nic = self.root / "class/net" / name
        nic.mkdir()
        (nic / "device").symlink_to(device)
        (nic / "address").write_text(address + "\n")
        (nic / "addr_assign_type").write_text(f"{assigned}\n")
        if wifi:
            (nic / "wireless").mkdir()
        return self

    def name(self) -> str:
        out = subprocess.run(
            ["sh", str(SCRIPT), "--print"], env={**os.environ, "ZOOMRIYA_SYS": str(self.root)},
            capture_output=True, text=True, check=True,
        )
        return out.stdout.strip()


class SetHostname(unittest.TestCase):
    def box(self) -> Box:
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        return Box(Path(d.name))

    def test_product_serial_first(self):
        box = self.box().dmi(product_serial="G6RVH40712", board_serial="MB25X00001", product_uuid="5a1e2b3c-1111-2222-3333-444455556666")
        self.assertEqual(box.name(), name_of("G6RVH40712"))

    def test_same_box_same_name(self):
        values = dict(product_serial="Default string", board_serial="MB25X00001")
        self.assertEqual(self.box().dmi(**values).name(), self.box().dmi(**values).name())

    def test_placeholders_are_skipped(self):
        for placeholder in PLACEHOLDERS:
            with self.subTest(placeholder=placeholder):
                box = self.box().dmi(product_serial=placeholder, board_serial="MB25X00001")
                self.assertEqual(box.name(), name_of("MB25X00001"))

    def test_firmware_uuid_when_no_serial(self):
        box = self.box().dmi(product_serial="Default string", board_serial="Default string", product_uuid="5a1e2b3c-1111-2222-3333-444455556666")
        self.assertEqual(box.name(), name_of("5a1e2b3c-1111-2222-3333-444455556666"))

    def test_spaces_do_not_count(self):
        self.assertEqual(self.box().dmi(product_serial="  G6RVH40712 ").name(), name_of("G6RVH40712"))

    def test_built_in_network_card_when_no_firmware_id(self):
        # Not by the cards' names (eth0 or eno1 depends on timing), by their
        # place on the board; never USB or Wi-Fi, never a made-up address.
        def box(first: str, second: str) -> Box:
            return (
                self.box().dmi(product_serial="Default string", board_serial="Default string", product_uuid="03000200-0400-0500-0006-000700080009")
                .nic("wlan0", "pci0000:00/0000:00:1c.0/0000:01:00.0", "aa:aa:aa:aa:aa:01", wifi=True)
                .nic(second, "pci0000:00/0000:00:1c.4/0000:03:00.0", "02:00:5e:00:00:03")
                .nic(first, "pci0000:00/0000:00:1c.2/0000:02:00.0", "02:00:5e:00:00:02")
                .nic("usb0", "pci0000:00/0000:00:14.0/usb1/1-1/1-1:1.0", "aa:aa:aa:aa:aa:00")
                .nic("veth0", "pci0000:00/0000:00:1c.1/0000:01:80.0", "aa:aa:aa:aa:aa:02", assigned=1)
            )
        self.assertEqual(box("eno1", "enp3s0").name(), name_of("02:00:5e:00:00:02"))
        self.assertEqual(box("eth1", "eth0").name(), name_of("02:00:5e:00:00:02"))

    def test_machine_id_last(self):
        machine_id = Path("/etc/machine-id")
        if not machine_id.exists():
            self.skipTest("no /etc/machine-id here")
        self.assertEqual(self.box().dmi(product_serial="Default string").name(), name_of(machine_id.read_text().strip()))


if __name__ == "__main__":
    unittest.main()
