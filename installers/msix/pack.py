"""Make a Windows app package (MSIX) of a distribution, on any system.

    python3 -I installers/msix/pack.py OUT ARCH VERSION PROGRAM WINDOW FOLDER [ARGUMENTS]
    python3 -I installers/msix/pack.py VERSION            only checks the version, before anything is compiled

ARCH is x64 or arm64, and VERSION has three parts, the first never 0, as the Microsoft Store has them. PROGRAM is the
program for the command line, and WINDOW the launcher, without a console, which the Start menu, links and files open.
FOLDER is the distribution's, or empty for ytre's own names. ARGUMENTS are for a test, which uses a port of its own.

A package is a ZIP file with a manifest and a block map: the SHA-256 of each 64 KiB of every file, which Windows checks
as it installs and reads them. It isn't signed here. The Store signs what it distributes.
"""

import base64
import hashlib
from pathlib import Path
import re
import struct
import sys
import zlib

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
import identity  # noqa: E402

HERE = Path(__file__).resolve().parent
BLOCK = 64 << 10
TYPES = (
    '<?xml version="1.0" encoding="UTF-8"?>\r\n'
    '<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">'
    '<Default Extension="exe" ContentType="application/x-msdownload"/>'
    '<Default Extension="png" ContentType="image/png"/>'
    '<Default Extension="xml" ContentType="application/vnd.ms-appx.manifest+xml"/>'
    '<Override PartName="/AppxBlockMap.xml" ContentType="application/vnd.ms-appx.blockmap+xml"/></Types>'
)


def family(id):
    """The package's family name: its name, and a digest of its publisher that Windows makes too."""
    n = int.from_bytes(hashlib.sha256(id["publisher"].encode("utf-16-le")).digest()[:8], "big") << 1
    letters = "0123456789abcdefghjkmnpqrstvwxyz"
    return id["package"] + "_" + "".join(letters[n >> 5 * i & 31] for i in range(12, -1, -1))


def deflate(data):
    """Each block compressed so that it can be read without the ones before it, and how the block map has it."""
    out, blocks = bytearray(), []
    c = zlib.compressobj(9, zlib.DEFLATED, -15)
    for at in range(0, len(data), BLOCK):
        block = data[at:at + BLOCK]
        piece = c.compress(block) + c.flush(zlib.Z_FULL_FLUSH)
        digest = base64.b64encode(hashlib.sha256(block).digest()).decode()
        blocks.append(f'<Block Hash="{digest}" Size="{len(piece)}"/>')
        out += piece
    return bytes(out + c.flush()), blocks


def package(files):
    """The package's bytes. The same files always give the same ones."""
    out, index, count = bytearray(), bytearray(), 0
    block_map = ['<?xml version="1.0" encoding="UTF-8" standalone="no"?>\r\n<BlockMap '
                 'xmlns="http://schemas.microsoft.com/appx/2010/blockmap" HashMethod="http://www.w3.org/2001/04/xmlenc#sha256">']

    def add(name, data):
        nonlocal count
        packed, blocks = deflate(data)
        path = name.encode("ascii")
        # Version 2.0, no flags, deflated, at the first moment a ZIP file can say.
        head = struct.pack("<HHHHHIIIHH", 20, 0, 8, 0, 33, zlib.crc32(data), len(packed), len(data), len(path), 0)
        index.extend(struct.pack("<IH", 0x02014B50, 20) + head + struct.pack("<HHHII", 0, 0, 0, 0, len(out)) + path)
        out.extend(struct.pack("<I", 0x04034B50) + head + path + packed)
        count += 1
        return f'<File Name="{name.replace("/", chr(92))}" Size="{len(data)}" LfhSize="{30 + len(path)}">{"".join(blocks)}</File>'

    for name, data in files:
        block_map.append(add(name, data))
    add("AppxBlockMap.xml", ("".join(block_map) + "</BlockMap>").encode())
    add("[Content_Types].xml", TYPES.encode())
    end = struct.pack("<IHHHHIIH", 0x06054B50, 0, 0, count, count, len(index), len(out), 0)
    return bytes(out + index + end)


def check(version):
    if not re.fullmatch(r"[1-9]\d{0,4}(\.(0|[1-9]\d{0,4})){2}", version) or max(map(int, version.split("."))) > 65535:
        raise SystemExit(f"a package's version has three parts, and the first is never 0: VERSION can't be {version}")


def files(arch, version, program, window, folder="", arguments=""):
    if arch not in ("x64", "arm64"):
        raise SystemExit("the package is for x64 or arm64")
    check(version)
    id = identity.read(folder)
    icons = (Path(folder) if folder else HERE.parent) / "icon"
    manifest = identity.fill((HERE / "AppxManifest.xml").read_text(encoding="utf-8"), id, VERSION=version + ".0", ARCH=arch,
                             ARGS=" " + arguments if arguments else "")
    return [
        (id["program"] + ".exe", Path(program).read_bytes()),
        (id["window"] + ".exe", Path(window).read_bytes()),
        *((f"Assets/{logo}.png", (icons / f"icon-{size}.png").read_bytes())
          for logo, size in (("StoreLogo", 50), ("Square150x150Logo", 150), ("Square44x44Logo", 44))),
        ("AppxManifest.xml", manifest.encode()),
    ]


if __name__ == "__main__":
    if len(sys.argv) == 2:
        check(sys.argv[1])
        raise SystemExit
    if not 7 <= len(sys.argv) <= 8:
        raise SystemExit(__doc__)
    Path(sys.argv[1]).write_bytes(package(files(*sys.argv[2:])))
    print(sys.argv[1], family(identity.read(sys.argv[6])))
