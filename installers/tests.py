"""Offline installer checks for the build job."""

import base64
from contextlib import redirect_stderr, redirect_stdout
import hashlib
from io import BytesIO, StringIO
from itertools import product
import json
import os
from pathlib import Path
import plistlib
import re
import shutil
import subprocess
import sys
import tarfile
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import Mock, call, patch
from xml.etree import ElementTree
import zipfile
import zlib

import identity
import smoke
from stage import stage

ROOT = Path(__file__).resolve().parent.parent
WEBAPPS = ROOT / "distributions/webapps.sh"

# How a computer finds an installed WebApps. An update looks for these, so they never change.
WEBAPPS_NAMES = {
    "macos download": "WebApps.dmg",
    "macos app": "WebApps.app",
    "macos programs": {"webapps-shell", "WebApps"},
    "macos name": "WebApps",
    "macos bundle": "sh.webapps.shell",
    "macos image": "sh.webapps.shell.dmg",
    "macos scheme": "webapps",
    "windows download": "webapps-shell-1.2.3-windows-x64-setup.exe",
    "windows programs": {"webapps-shell.exe", "WebApps.exe"},
    "windows id": "webapps-shell",
    "windows name": "WebApps",
    "windows folder": r"{autopf}\WebApps",
    "windows shortcut": r"{autoprograms}\WebApps.lnk",
    "windows files": r"Software\Classes\WebApps.App",
    "windows scheme": r"Software\Classes\webapps",
    "linux download": "webapps-shell-1.2.3-linux-amd64.run",
    "linux name": "WebApps",
    "linux folder": "/home/p/.local/opt/webapps-shell",
    "linux command": "/home/p/.local/bin/webapps-shell",
    "linux menu": "/home/p/.local/share/applications/webapps-shell.desktop",
    "linux types": "/home/p/.local/share/mime/packages/webapps-shell.xml",
    "linux data": "/home/p/.config/webapps-shell",
    "linux scheme": "webapps",
    "macos data": "~/Library/Application Support/webapps-shell",
}


def linux_installer(**values):
    """The Linux installer as build.sh fills it in for webapps.sh, without its payload."""
    template = (ROOT / "installers/linux/installer.sh").read_text(encoding="utf-8")
    return identity.fill(template, identity.read(WEBAPPS), CARRIES="", VERSION="1", **values)


def names(distribution):
    """Builds every installer of a distribution with stand-ins for the tools, and reads the names in them."""
    with TemporaryDirectory() as tmp:
        home = Path(tmp).resolve()
        tools, dist, kept = home / "bin", home / "out", home / "kept"
        tools.mkdir()
        kept.mkdir()
        (tools / "python3").symlink_to(sys.executable)
        for name in "awk bash cat chmod cp dirname grep gzip ln ls mkdir mktemp mv readlink rm sort tail tar touch".split():
            (tools / name).symlink_to(shutil.which(name))
        mock = tools / "mock"
        mock.write_text(r"""#!/bin/sh
set -eu
name=${0##*/}
echo "$name $*" >> "$HOME/log"
case "$name" in
    go) while [ $# -gt 0 ]; do if [ "$1" = -o ]; then echo program > "$2"; fi; shift; done ;;
    otool) echo "minos 13.0" ;;
    osacompile) mkdir -p "$2/Contents/Resources"; cp "$3" "$HOME/kept/launcher" ;;
    lipo) : > "$3" ;;
    hdiutil) if [ "$1" = create ]; then for image do :; done; cp -R "$9" "$HOME/kept/image"; : > "$image"; fi ;;
    docker)
        for arg do case "$arg" in *:/work) stage=${arg%:/work} ;; /DArch=*) arch=${arg#*=} ;; /DStem=*) stem=${arg#*=} ;; /DFileVersion=*) version=${arg#*=} ;; /D*) printf '%s\n' "${arg#/D}" ;; esac; done > "$HOME/kept/defines"
        ls "$stage/$arch" > "$HOME/kept/stage"
        cp "$stage/setup.iss" "$HOME/kept/"
        : > "$stage/out/$stem-$version-windows-$arch-setup.exe" ;;
esac
""")
        mock.chmod(0o700)
        for name in "go otool osacompile iconutil plutil xattr lipo codesign hdiutil docker sips".split():
            (tools / name).symlink_to(mock)
        env = dict(PATH=str(tools), HOME=str(home), SRC=str(home), TMPDIR=str(home), DIST=str(dist), VERSION="1.2.3",
                   MAC_SIGN="", DISTRIBUTION=str(distribution))
        # Icons come from the folder, as on a computer without sips, but for the Mac.
        result = subprocess.run(["bash", ROOT / "installers/build.sh", "macos"], env=env, capture_output=True, text=True, timeout=60)
        assert result.returncode == 0, result.stderr
        (tools / "sips").unlink()
        result = subprocess.run(["bash", ROOT / "installers/build.sh", "windows", "linux"], env=env, capture_output=True, text=True, timeout=60)
        assert result.returncode == 0, result.stderr

        app, = (p for p in (kept / "image").iterdir() if p.name.endswith(".app"))
        info = plistlib.loads((app / "Contents/Info.plist").read_bytes())
        programs = {p.name for p in (app / "Contents/Helpers").iterdir()}
        window = identity.read(distribution)["window"]
        assert f"Contents/Helpers/{window}" in (kept / "launcher").read_text() and window in programs
        assert [t["UTTypeIdentifier"] for t in info["UTExportedTypeDeclarations"]] == ["sh.webapps.app"]

        defines = dict(line.split("=", 1) for line in (kept / "defines").read_text().splitlines())
        setup = re.sub(r"\{#(\w+)\}", lambda m: defines.get(m[1], m[0]), (kept / "setup.iss").read_text(encoding="utf-8"))
        one = lambda pattern, text: re.search(pattern, text, re.M)[1]
        download, = (p.name for p in dist.iterdir() if "windows-x64" in p.name)

        run, = (p for p in dist.iterdir() if "linux-amd64" in p.name)
        head = run.read_bytes().split(b"\n__PAYLOAD__\n")[0].decode()
        shown = head[head.index("NAME="):head.index("YES=0")]
        shown += 'printf "%s\n" "$NAME" "$DIR" "$LINK" "$DESKTOP" "$MIME" "$DATA" "$SCHEME"'
        linux = subprocess.run(["/bin/sh", "-euc", shown], env={"HOME": "/home/p"}, capture_output=True, text=True, check=True).stdout.splitlines()
        conclusion = identity.fill((ROOT / "installers/macos/resources/conclusion.html").read_text(), identity.read(distribution))
        image, = (p.name for p in dist.iterdir() if p.suffix == ".dmg")
        return {
            "macos download": image,
            "macos app": app.name,
            "macos programs": programs,
            "macos name": info["CFBundleName"],
            "macos bundle": info["CFBundleIdentifier"],
            "macos image": info["CFBundleIdentifier"] + ".dmg",
            "macos scheme": info["CFBundleURLTypes"][0]["CFBundleURLSchemes"][0],
            "macos data": one(r"(~/Library/Application Support/[^.]+)\.", conclusion),
            "windows download": download,
            "windows programs": {n for n in (kept / "stage").read_text().split() if n.endswith(".exe")},
            "windows id": one(r"^AppId=(.*)$", setup),
            "windows name": one(r"^AppName=(.*)$", setup),
            "windows folder": one(r"^DefaultDirName=(.*)$", setup),
            "windows shortcut": one(r"ExpandConstant\('(\{autoprograms\}[^']+\.lnk)'\)", setup),
            "windows files": one(r"PackageKey = '(.*)';", setup),
            "windows scheme": one(r"LinkKey = '(.*)';", setup),
            "linux download": run.name,
            **dict(zip(("linux name", "linux folder", "linux command", "linux menu", "linux types", "linux data", "linux scheme"), linux)),
        }


@unittest.skipIf(os.name == "nt", "POSIX build script")
class IdentityTests(unittest.TestCase):
    def test_webapps_sh_installs_by_the_names_it_always_had(self):
        self.assertEqual(names(WEBAPPS), WEBAPPS_NAMES)

    def test_a_plain_build_shares_none_of_them(self):
        plain = names("")
        self.assertEqual(set(plain), set(WEBAPPS_NAMES))
        for what, name in plain.items():
            with self.subTest(what):
                if isinstance(name, set):
                    self.assertFalse({n.casefold() for n in name} & {n.casefold() for n in WEBAPPS_NAMES[what]})
                    self.assertEqual(len({n.casefold() for n in name}), 2)
                else:
                    self.assertNotEqual(name.casefold(), WEBAPPS_NAMES[what].casefold())
        self.assertEqual(plain["macos bundle"], "dev.ytre.shell")
        ours, webapps = identity.read(), identity.read(WEBAPPS)
        self.assertEqual([k for k in ours if ours[k].casefold() == webapps[k].casefold()], [])
        for icon in [*(WEBAPPS / "icon").iterdir(), *(WEBAPPS / "page").iterdir()]:
            own = ROOT / ("installers/icon" if icon.parent.name == "icon" else "internal/shell/page") / icon.name
            self.assertNotEqual(icon.read_bytes(), own.read_bytes(), icon.name)

    def test_the_program_is_built_with_a_distributions_names_and_icons(self):
        replace = json.loads(identity.overlay(WEBAPPS, "internal/shell/enroll.empty=/checked/enroll.json"))["Replace"]
        self.assertEqual(replace.pop("internal/shell/enroll.empty"), "/checked/enroll.json")
        self.assertEqual(replace.pop("internal/identity/ytre.json"), str(WEBAPPS / "identity.json"))
        self.assertEqual({Path(f).name for f in replace}, {p.name for p in (WEBAPPS / "page").iterdir()})
        for file, icon in replace.items():
            self.assertTrue((ROOT / file).is_file() and Path(icon).is_file(), file)
        self.assertEqual(json.loads(identity.overlay()), {"Replace": {}})


    def test_the_raspberry_pi_has_a_name_for_its_network(self):
        with TemporaryDirectory() as tmp:
            folder = Path(tmp, "distribution")
            shutil.copytree(WEBAPPS, folder)
            names = json.loads((folder / "identity.json").read_text())
            for tool, does in {
                "sips": "", "go": """while [ $# -gt 0 ]; do if [ "$1" = -o ]; then echo program >"$2"; fi; shift; done""",
                "docker": """for arg do case "$arg" in
*:/src:ro) cp "${arg%:/src:ro}/config.yaml" "$TMPDIR/config" ;;
*:/out) echo image >"${arg%:/out}/image" ;;
esac; done""",
            }.items():
                Path(tmp, tool).write_text(f"#!/bin/sh\n{does}\n")
                Path(tmp, tool).chmod(0o700)
            env = dict(PATH=f"{tmp}:{os.environ['PATH']}", TMPDIR=tmp, SRC=tmp, DIST=f"{tmp}/out", DISTRIBUTION=str(folder))
            for name, host in {"WebApps": "webapps", "My web_apps 2.0": "my-web-apps-2-0"}.items():
                (folder / "identity.json").write_text(json.dumps({**names, "name": name}))
                built = subprocess.run(["bash", ROOT / "installers/build.sh", "raspberrypi"], env=env, capture_output=True, text=True, timeout=60)
                self.assertEqual(built.returncode, 0, built.stderr)
                self.assertIn(f"\n  hostname: {host}\n", Path(tmp, "config").read_text())

    @unittest.skipUnless(shutil.which("go"), "needs Go")
    def test_a_name_the_program_would_refuse_stops_the_build(self):
        with TemporaryDirectory() as tmp:
            home = Path(tmp).resolve()
            folder, tools = home / "distribution", home / "bin"
            shutil.copytree(WEBAPPS, folder)
            tools.mkdir()
            (tools / "sips").symlink_to(shutil.which("true"))
            compiler = tools / "go"
            compiler.write_text(f"""#!/bin/sh
if [ "$1" = run ]; then exec "{shutil.which("go")}" "$@"; fi
echo "$*" >>"{home}/built"
""")
            compiler.chmod(0o700)
            names = json.loads((folder / "identity.json").read_text())
            env = dict(os.environ, PATH=f"{tools}:{os.environ['PATH']}", TMPDIR=tmp, SRC=f"{ROOT}/.", DIST=f"{tmp}/out", DISTRIBUTION=str(folder))
            for change in ({}, {"rank": "First"}, {"address": "0.0.0.0:8099"}, {"data": "../x"}, {"name": "Web/Apps"}):
                with self.subTest(change=change):
                    (folder / "identity.json").write_text(json.dumps({**names, **change}))
                    (home / "built").unlink(missing_ok=True)
                    built = subprocess.run(["bash", ROOT / "installers/build.sh", "program"], env=env, capture_output=True, text=True, timeout=120)
                    self.assertEqual((built.returncode, (home / "built").exists()), (1, False) if change else (0, True), built.stderr)
                    for field in change:
                        self.assertIn(f"{field.capitalize()} can't be", built.stderr)


class PackageTests(unittest.TestCase):
    """The Windows package (msix/pack.py). Windows installs it in the Windows package workflow."""

    def make(self, folder, version="1.2.3"):
        with TemporaryDirectory() as tmp:
            program, window, out = Path(tmp, "a.exe"), Path(tmp, "b.exe"), Path(tmp, "out.msix")
            program.write_bytes(bytes(range(256)) * 700)
            window.write_bytes(b"MZ" * (32 << 10))  # one whole block
            made = subprocess.run([sys.executable, "-I", str(ROOT / "installers/msix/pack.py"), str(out), "arm64", version,
                                   str(program), str(window), str(folder)], capture_output=True, text=True, timeout=60)
            return made, out.read_bytes() if out.exists() else b""

    def test_every_file_is_in_the_block_map(self):
        made, data = self.make(WEBAPPS)
        self.assertEqual(made.returncode, 0, made.stderr)
        self.assertIn("Matapao.WebApps_dcxgw3nppq5x6", made.stdout)  # as Partner Center has it
        self.assertEqual(data, self.make(WEBAPPS)[1])
        with zipfile.ZipFile(BytesIO(data)) as z:
            self.assertIsNone(z.testzip())
            files = {i.filename: i for i in z.infolist()}
            ns = {"b": "http://schemas.microsoft.com/appx/2010/blockmap"}
            listed = ElementTree.fromstring(z.read("AppxBlockMap.xml")).findall("b:File", ns)
            self.assertEqual({f.get("Name").replace("\\", "/") for f in listed}, files.keys() - {"AppxBlockMap.xml", "[Content_Types].xml"})
            for f in listed:
                i = files[f.get("Name").replace("\\", "/")]
                whole, start = z.read(i), i.header_offset + int(f.get("LfhSize"))
                self.assertEqual(int(f.get("Size")), len(whole))
                for n, block in enumerate(f.findall("b:Block", ns)):
                    size = int(block.get("Size"))
                    piece = zlib.decompressobj(-15).decompress(data[start:start + size])
                    self.assertEqual(piece, whole[n << 16:n + 1 << 16])
                    self.assertEqual(base64.b64decode(block.get("Hash")), hashlib.sha256(piece).digest())
                    start += size
                self.assertEqual(n + 1, -(-len(whole) >> 16))
            manifest = ElementTree.fromstring(z.read("AppxManifest.xml"))
        own = manifest.find("{http://schemas.microsoft.com/appx/manifest/foundation/windows10}Identity").attrib
        self.assertEqual(own, {"Name": "Matapao.WebApps", "Publisher": "CN=1A11FE94-B072-4751-8A48-802CFD3217BC",
                               "Version": "1.2.3.0", "ProcessorArchitecture": "arm64"})
        self.assertNotIn("@", ElementTree.tostring(manifest, encoding="unicode"))

    def test_versions_the_store_refuses(self):
        for version in ("0.1.0", "1.0", "1.0.0.1", "1.0.70000", "1.00.0"):
            made, data = self.make("", version)
            self.assertTrue(made.returncode and not data, version)

    @unittest.skipIf(os.name == "nt", "POSIX build script")
    def test_a_version_the_store_refuses_is_said_before_anything_is_compiled(self):
        with TemporaryDirectory() as tmp:
            for name in ("go", "sips"):
                Path(tmp, name).write_text('#!/bin/sh\necho "$0 $*" >>"$TMPDIR/log"\n')
                Path(tmp, name).chmod(0o700)
            env = dict(PATH=f"{tmp}:{os.environ['PATH']}", TMPDIR=tmp, SRC=tmp, DIST=f"{tmp}/out")
            built = subprocess.run(["bash", ROOT / "installers/build.sh", "msix"], env=env, capture_output=True, text=True, timeout=60)
            self.assertNotEqual(built.returncode, 0)
            self.assertIn("three parts", built.stderr)
            self.assertNotIn("go build", Path(tmp, "log").read_text())


@unittest.skipIf(os.name == "nt", "POSIX script")
class CardTests(unittest.TestCase):
    """The Raspberry Pi's start (raspberrypi, 96ytre-card), with a folder for each partition and stand-ins for what
    works on disks."""

    LAYER = ROOT / "installers/raspberrypi/layer"
    NAMES = "etc/NetworkManager/dnsmasq-shared.d/ytre.conf"
    HOST = "add"  # begins another word in NAMES too: address
    TOOL = r"""#!/bin/sh
set -eu
echo "${0##*/} $*" >>"$ROOT/log"
from= at=
for word do from=$at at=$word; done
case "${0##*/} $*" in
"mount -t vfat"* | "mount -t ext4"*) [ ! -e "$from/broken" ] && rmdir "$at" && ln -s "$from" "$at" ;;
umount*) rm "$at" && mkdir "$at" ;;
e2fsck*) [ ! -e "$at/broken" ] || exit 8 ;;
mkfs.ext4*) rm -r "$at" && mkdir "$at" ;;
sfdisk*) cat >>"$ROOT/log" ;;
esac
"""

    def filled(self, file):
        return identity.fill(file.read_text(encoding="utf-8"), identity.read(WEBAPPS), HOST=self.HOST)

    def connect(self, root, disk, major, files):
        """Connects a card, as the kernel lists it. files are what its partitions hold."""
        for n in range(1, 5):
            part = f"{disk}{'p' if disk[-1].isdigit() else ''}{n}"
            listed = root / "sys/devices" / disk / part
            listed.mkdir(parents=True)
            (listed / "partition").write_text(f"{n}\n")
            (listed / "start").write_text(f"{8192 * n}\n")
            for link in (root / f"sys/dev/block/{major}:{n}", root / "sys/class/block" / part):
                link.parent.mkdir(parents=True, exist_ok=True)
                link.symlink_to(listed)
            (root / "dev" / part).mkdir(parents=True)
        (root / "sys/devices" / disk / "size").write_text(f"{major << 20}\n")
        for file, text in files.items():
            (root / "dev" / file).parent.mkdir(parents=True, exist_ok=True)
            (root / "dev" / file).write_text(text)

    def start(self, root, system, links):
        """Starts the script with /sysroot from the partition system, and returns its result and what the tools did.
        links are the partitions that have a name by the signature, which is the same on every card."""
        for folder in ("sysroot/data", "sysroot/home/ytre", "sysroot/var/lib/systemd", "sysroot/etc/NetworkManager/dnsmasq-shared.d",
                       "bin", "dev/disk/by-partuuid", "proc/self", "proc/sys/kernel/random"):
            (root / folder).mkdir(parents=True)
        (root / "sysroot/etc/hostname").write_text(self.HOST + "\n")
        (root / "sysroot" / self.NAMES).write_text(self.filled(self.LAYER / "ytre-host.d/customize.overlay" / self.NAMES))
        (root / "proc/sys/kernel/random/uuid").write_text("0f1e2d3c-4b5a-4678-8796-a5b4c3d2e1f0\n")
        (root / "proc/cmdline").write_text("console=tty1 root=PARTUUID=79747265-02 rootfstype=erofs ro\n")
        (root / "proc/self/mountinfo").write_text(
            f"22 1 0:2 / {root} rw - rootfs none rw\n36 22 {system} / {root}/sysroot ro,relatime - erofs /dev/root ro\n")
        for part in links:
            (root / f"dev/disk/by-partuuid/79747265-0{part[-1]}").symlink_to(root / "dev" / part)
        tool = root / "bin/tool"
        tool.write_text(self.TOOL)
        tool.chmod(0o700)
        for name in "mount umount udevadm sfdisk partx mkfs.ext4 e2fsck".split():
            (root / "bin" / name).symlink_to(tool)
        script = self.filled(next(self.LAYER.rglob("ytre-card.sh")))
        (root / "card.sh").write_text(re.sub(r"(?<![\w}])/(dev|proc|run|sysroot|sys)\b", rf"{root}/\1", script))
        done = subprocess.run(["sh", root / "card.sh"], env={"PATH": f"{root}/bin:/usr/bin:/bin", "ROOT": str(root)},
                              capture_output=True, text=True, timeout=30)
        return done, (root / "log").read_text().replace(str(root), "").splitlines()

    def test_only_the_card_it_runs_from_is_written(self):
        # A new card in the slot, and one with a person's web apps in a reader.
        for runs, *names in product(("mmcblk0p", "sda"), repeat=3):
            with self.subTest(runs=runs, names=names), TemporaryDirectory() as tmp:
                root = Path(tmp).resolve()
                self.connect(root, "mmcblk0", 179, {"mmcblk0p1/first-start": ""})
                self.connect(root, "sda", 8, {"sda4/home/ytre/app.webapp": "kept", "sda4/system/machine-id": "old\n"})
                done, log = self.start(root, {"mmcblk0p": "179:2", "sda": "8:2"}[runs], [names[0] + "1", names[1] + "4"])
                self.assertEqual(done.returncode, 0, done.stderr)
                new = runs == "mmcblk0p"
                self.assertEqual([line.split()[-1] for line in log if line.startswith("mkfs")], ["/dev/mmcblk0p4"] if new else [])
                self.assertEqual([line.split()[-1] for line in log if line.startswith("sfdisk")], ["/dev/mmcblk0"] if new else [])
                self.assertEqual((root / "dev/sda4/home/ytre/app.webapp").read_text(), "kept")
                self.assertEqual((root / "dev/sda4/system/machine-id").read_text(), "old\n")
                self.assertEqual((root / "dev/mmcblk0p1/first-start").exists(), not new)
                self.assertEqual((root / "dev/mmcblk0p4/system").exists(), new)

    def test_data_that_cant_be_read_is_made_anew_only_when_asked(self):
        for asked in (False, True):
            with self.subTest(asked=asked), TemporaryDirectory() as tmp:
                root = Path(tmp).resolve()
                self.connect(root, "sda", 8, {"sda4/broken": "", **({"sda1/start-over.txt": ""} if asked else {})})
                done, log = self.start(root, "8:2", ["sda1", "sda4"])
                self.assertEqual(done.returncode == 0, asked, done.stderr)
                self.assertEqual([line.split()[-1] for line in log if line.startswith("mkfs")], ["/dev/sda4"] if asked else [])
                self.assertEqual((root / "run/ytre/start-over").exists(), asked)
                self.assertFalse((root / "dev/sda1/start-over.txt").exists())

    def test_each_new_computer_has_a_name_of_its_own_and_keeps_it(self):
        for files, name in (
            ({"sda1/first-start": ""}, "add-0f1e"),
            ({"sda4/system/machine-id": "a1b2\n", "sda4/system/hostname": "add-a1b2\n"}, "add-a1b2"),
            ({"sda4/system/machine-id": "a1b2\n"}, self.HOST),  # set up when every card had one name
        ):
            with self.subTest(name), TemporaryDirectory() as tmp:
                root = Path(tmp).resolve()
                self.connect(root, "sda", 8, files)
                done, _ = self.start(root, "8:2", ["sda1", "sda4"])
                self.assertEqual(done.returncode, 0, done.stderr)
                self.assertEqual((root / "sysroot/etc/hostname").read_text(), name + "\n")
                self.assertEqual(re.findall("^address=.*", (root / "sysroot" / self.NAMES).read_text(), re.M),
                                 [f"address=/{name}.local/10.42.0.1", f"address=/{name}/10.42.0.1"])


class InstallerTests(unittest.TestCase):
    def test_staging_failure_never_publishes_a_partial_app(self):
        with TemporaryDirectory() as tmp, redirect_stdout(StringIO()):
            root = Path(tmp)
            app = root / "app"
            assets = app / "assets"
            assets.mkdir(parents=True)
            (app / "index.html").write_text('<script src="assets/ui.js"></script>')
            (app / "app.json").write_text('{"id":"demo","version":"1"}')
            (assets / "ui.js").write_bytes(b"x" * (2 << 20))
            assets.chmod(0)
            try:
                if os.access(assets, os.R_OK):
                    self.skipTest("the test user can read a mode 000 directory")
                with self.assertRaises(PermissionError):
                    stage(app, root)
                self.assertFalse((root / "carried-files").exists())
            finally:
                assets.chmod(0o700)

    def test_receipt_covers_every_byte(self):
        with TemporaryDirectory() as tmp, redirect_stdout(StringIO()):
            root = Path(tmp)
            app = root / "app"
            app.mkdir()
            (app / "index.html").write_bytes(b"x" * (2 << 20) + b"end")
            (app / "app.json").write_text('{"id":"demo","version":"1"}')
            stage(app, root)
            entries = (root / "carried-files").read_text().splitlines()
            self.assertCountEqual(entries, [
                f"{hashlib.sha256(f.read_bytes()).hexdigest()}  demo/{f.name}" for f in app.iterdir()
            ])

    def test_manifest_fields(self):
        valid = '"graph":{"id":"node"},"extensions":{"A":1,"a":2},"x-ß":1,"x-ss":2'
        for extra in ('"id":"second"', '"ID":"second"', '"Id":"second"',
                      '"version":"2"', '"VERSION":"2"', '"verſion":"2"',
                      '"editable":false,"Editable":true', '"https":[],"httpſ":[]',
                      '"graph":{"clients":{"api":{"url":"a","url":"b"}}}',
                      r'"extensions":[{"a":1,"\u0061":2}]', valid):
            with self.subTest(extra=extra), TemporaryDirectory() as tmp, redirect_stdout(StringIO()):
                root = Path(tmp)
                app = root / "app"
                app.mkdir()
                (app / "index.html").write_text("<html></html>")
                manifest = ('{"id":"first","version":"1",' + extra + '}').encode("utf-8")
                (app / "app.json").write_bytes(manifest)
                if extra == valid:
                    stage(app, root)
                    self.assertEqual((root / "apps" / "first" / "app.json").read_bytes(), manifest)
                else:
                    with self.assertRaises(ValueError):
                        stage(app, root)
                    self.assertFalse((root / "carried-files").exists())

    def test_no_request_on_bind_failure_and_shutdown_is_bounded(self):
        with TemporaryDirectory() as tmp, redirect_stderr(StringIO()):
            root = Path(tmp)
            (root / "token").write_text("fixture")
            child = Mock(stdout=[b"listen: address already in use"])
            child.wait.side_effect = [subprocess.TimeoutExpired("fixture", 15), 0]
            with patch.dict("os.environ", DATA=tmp, SHIPPED="demo"), \
                    patch.object(subprocess, "Popen", return_value=child), \
                    patch.object(smoke, "HTTPConnection") as request:
                with self.assertRaisesRegex(SystemExit, "did not shut down"):
                    smoke.smoke("fixture", root)
                request.assert_not_called()
                child.kill.assert_called_once()
                self.assertEqual(child.wait.call_args_list, [call(timeout=15), call(timeout=5)])

    def test_rename_refused_by_operating_system(self):
        with TemporaryDirectory() as tmp, patch.dict("os.environ", NAME="Office", SHIPPED=""):
            root = Path(tmp)
            (root / "token").write_text("fixture")
            with patch.object(smoke, "HTTPConnection") as request:
                responses = [
                    (200, b""), (200, b'{"apps":[{"id":"demo","url":"http://demo.localhost:4721/"}]}'),
                    (200, b"demo page"), (404, b""), (200, b"claude-code"), (401, b""),
                    (200, b'{"name":"Office","error":"rename failed"}'),
                ]
                request.return_value.getresponse.side_effect = [
                    Mock(status=status, read=Mock(return_value=body)) for status, body in responses
                ]
                with self.assertRaisesRegex(SystemExit, "menu entry"):
                    smoke.check("fixture", root, root, "demo", Mock(**{"poll.return_value": None}), "127.0.0.1:4721")

    # An update goes where the earlier one is, unless UsePreviousAppDir says no. The workflow installs one elsewhere.
    def test_windows_asks_for_no_folder(self):
        setup = (Path(__file__).with_name("windows") / "setup.iss").read_text(encoding="utf-8")
        self.assertIn("\nDisableDirPage=yes\n", setup)
        self.assertNotIn("UsePreviousAppDir=", setup)

    # The other is a command-line program: opened by the desktop, it shows a terminal.
    def test_windows_uses_one_launcher(self):
        script = Path(__file__).with_name("windows") / "setup.iss"
        setup = script.read_text(encoding="utf-8").split("[Code]", 1)[0].splitlines()
        self.assertIn("AppId={#Setup}", setup)
        self.assertIn("UninstallLogMode=overwrite", setup)
        shortcut, = (line for line in setup if line.startswith("Name:"))
        finish, = (line for line in setup if line.startswith("Filename:"))
        for entry in (shortcut, finish):
            self.assertIn(r'Filename: "{app}\{#Window}.exe"', entry)
        self.assertIn('Parameters: "open"', shortcut)
        self.assertIn("AfterInstall: PinShortcut", shortcut)
        self.assertIn('Parameters: "{#FirstArgs}"', finish)
        handlers = [line for line in setup if r"\shell\open\command" in line]
        self.assertEqual(len(handlers), 2)
        for entry in handlers:
            self.assertIn(r'ValueData: """{app}\{#Window}.exe"" open ""%1"""', entry)
            self.assertIn("Check: Register", entry)
        self.assertFalse(any(r"\desktop" in line for line in setup if line.startswith("Source:")))

    @unittest.skipIf(os.name == "nt", "POSIX installer script")
    def test_macos_downloads(self):
        # Run the build with an isolated PATH. Neither a signing identity nor a Mac is needed.
        with TemporaryDirectory() as tmp:
            home = Path(tmp)
            tools, dist, app = home / "bin", home / "out", home / "demo"
            tools.mkdir()
            app.mkdir()
            (app / "app.json").write_text('{"id":"demo","version":"1"}')
            (app / "index.html").write_text("demo")
            (tools / "python3").symlink_to(sys.executable)
            for name in "awk bash cp dirname grep ln ls mkdir mktemp mv readlink rm sort tail".split():
                (tools / name).symlink_to(shutil.which(name))
            mock = tools / "mock"
            mock.write_text(r"""#!/bin/sh
set -eu
name=${0##*/}
echo "$name $*" >> "$HOME/log"
case "$name" in
    security) echo "Application ID"; echo "Installer ID" ;;
    otool) echo "minos 13.0" ;;
    osacompile) mkdir -p "$2/Contents/Resources" ;;
    lipo) : > "$3" ;;
    hdiutil)
        if [ "$1" = create ]; then
            while [ "$1" != -srcfolder ]; do shift; done
            test "$(ls -A "$2")" = "Applications
WebApps.app"
            test "$(readlink "$2/Applications")" = /Applications
            test -f "$2/WebApps.app/Contents/Helpers/webapps-shell"
            printf "disk image" > "$3"
        fi ;;
    pkgbuild)
        if [ "$1" = --root ]; then
            test ! -L "$2/Applications"
            test -f "$2/WebApps.app/Contents/Resources/apps/demo/app.json"
        fi ;;
    productbuild) for output do :; done; : > "$output" ;;
    xcrun)
        if [ "$1 $2" = "notarytool submit" ]; then
            printf '{"status":"%s"}' "${RESULT:-Accepted}"
            exit "${SUBMIT_EXIT:-0}"
        fi ;;
esac
""")
            mock.chmod(0o700)
            for name in ("go otool osacompile sips iconutil plutil xattr lipo codesign security hdiutil "
                         "pkgbuild productbuild xcrun spctl").split():
                (tools / name).symlink_to(mock)
            env = dict(PATH=str(tools), HOME=tmp, SRC=tmp, TMPDIR=tmp, DIST=str(dist), DISTRIBUTION=str(WEBAPPS))

            def build(expect=0, **options):
                (home / "log").write_text("")
                result = subprocess.run(["bash", Path(__file__).with_name("build.sh"), "macos"],
                                        env=dict(env, **options), capture_output=True, timeout=30)
                self.assertEqual(result.returncode, expect, result.stderr)
                return (home / "log").read_text()

            signed = dict(MAC_SIGN="Application ID", MAC_NOTARY="profile")
            build(2, MAC_NOTARY="profile")
            build(2, APP=str(app), **signed)
            build(1, RESULT="Invalid", **signed)
            self.assertEqual(list(dist.iterdir()), [])
            self.assertNotIn("security", build())
            image = dist / "WebApps.dmg"
            image.write_bytes(b"previous")
            build(1, SUBMIT_EXIT="1", **signed)
            self.assertEqual(image.read_bytes(), b"previous")
            log = build(**signed)
            self.assertEqual(image.read_bytes(), b"disk image")
            self.assertEqual([p.name for p in dist.iterdir()], ["WebApps.dmg"])
            self.assertIn("codesign --sign Application ID --timestamp", log)
            self.assertIn("xcrun stapler validate", log)
            self.assertIn("spctl --assess --type open --context context:primary-signature", log)
            self.assertNotIn("pkgbuild", log)
            log = build(APP=str(app), MAC_INSTALLER_SIGN="Installer ID", **signed)
            self.assertTrue((dist / "demo-1-macos-universal.pkg").is_file())
            self.assertIn("--sign Installer ID --timestamp", log)
            self.assertIn("spctl --assess --type install", log)
            self.assertIn("BundleIsRelocatable -bool false", log)
            self.assertNotIn("hdiutil", log)

    @unittest.skipIf(os.name == "nt", "POSIX installer script")
    def test_linux_keeps_other_mime_associations(self):
        with TemporaryDirectory() as tmp:
            home = Path(tmp).resolve()
            env = dict(HOME=str(home), PATH=f"{home}:/usr/bin:/bin")
            root = home / ".local/opt/webapps-shell"
            root.mkdir(parents=True)
            (root / ".webapps-install").write_text(str(root) + "\n")
            mime = home / ".local/share/mime/packages/webapps-shell.xml"
            mime.parent.mkdir(parents=True)
            custom = '<mime-info><mime-type type="application/x-webapp"/><mime-type type="text/plain"/></mime-info>'
            mime.write_text(custom)
            for name in ("flock", "update-mime-database"):
                (home / name).symlink_to("/usr/bin/true")
            script = home / "installer.sh"
            script.write_text(linux_installer())
            result = subprocess.run(["sh", script, "--yes", "--uninstall"], env=env, capture_output=True, timeout=15)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertFalse(root.exists())
            self.assertEqual(mime.read_text(), custom)

    def linux_setup(self, home):
        """The Linux installer with a tiny payload, in a home folder that is also first on PATH."""
        script = home / "setup.run"
        arch = {"x86_64": "amd64", "aarch64": "arm64"}.get(os.uname().machine, os.uname().machine)
        script.write_text(linux_installer(ARCH=arch))
        with script.open("ab") as output, tarfile.open(mode="w:gz", fileobj=output) as archive:
            for name in ("webapps-shell", "WebApps", "icon.png"):
                archive.addfile(tarfile.TarInfo(name))
        for name in ("xdg-mime", "update-mime-database", "update-desktop-database"):
            (home / name).symlink_to(shutil.which("true"))
        return script

    def linux_run(self, home):
        """Runs that installer from home, on any system: what other systems' tools don't take of GNU's is stood in for."""
        script = self.linux_setup(home)
        if not sys.platform.startswith("linux"):
            for name, does in {"flock": "", "mv": '[ "$1" != -T ] || shift; exec /bin/mv "$@"',
                               "ln": '[ "$1" = -sT ] && shift && exec /bin/ln -s "$@"'}.items():
                (home / name).write_text(f"#!/bin/sh\n{does}\n")
                (home / name).chmod(0o700)

        def run(expect, *args, answers=None):
            done = subprocess.run(["sh", script, *(() if answers else ("--yes",)), *args], cwd=home, input=answers, text=True,
                                  capture_output=True, env=dict(HOME=str(home), PATH=f"{home}:/usr/bin:/bin"), timeout=15)
            self.assertEqual(done.returncode, expect, done.stderr)
            return done.stdout + done.stderr

        return run

    # A folder named ~ would be deleted by someone who tidies up, with their home folder.
    @unittest.skipIf(os.name == "nt", "POSIX installer script")
    def test_linux_reads_the_sign_of_the_home_folder(self):
        with TemporaryDirectory() as tmp:
            home = Path(tmp).resolve()
            run, chosen = self.linux_run(home), home / "tools/webapps"
            self.assertIn(f"  {chosen}/ ", run(1, answers="~/tools/webapps\nn\n"))
            run(1, "--dir=~someone/webapps")
            run(0, "--dir=~/tools/webapps")
            self.assertTrue((chosen / "webapps-shell").exists())
            self.assertEqual(list(home.glob("~*")), [])

    @unittest.skipIf(os.name == "nt", "POSIX installer script")
    def test_linux_finds_the_one_that_is_installed(self):
        with TemporaryDirectory() as tmp:
            home = Path(tmp).resolve()
            run, chosen, usual = self.linux_run(home), home / "tools/webapps", home / ".local/opt/webapps-shell"
            link, receipt = home / ".local/bin/webapps-shell", chosen / ".webapps-install"
            run(0, "--dir", str(chosen))
            (chosen / "webapps-shell").write_text("an earlier version")
            self.assertIn(f"[{chosen}]", run(1, answers="\nn\n"))
            run(0)
            self.assertEqual((chosen / "webapps-shell").read_text(), "")
            self.assertIn(f"installed in {chosen}", run(1, "--dir", str(usual)))
            self.assertFalse(usual.exists())
            # Where the link leads is an installation only when the folder's own receipt says so.
            receipt.write_text(f"{usual}\n")
            self.assertIn("Another program", run(1))
            self.assertIn("isn't installed", run(0, "--uninstall"))
            receipt.write_text(f"{chosen}\n")
            run(0, "--uninstall")
            self.assertFalse(chosen.exists() or os.path.lexists(link))

    @unittest.skipUnless(sys.platform.startswith("linux"), "Linux self-extracting installer")
    def test_linux_publication_failure(self):
        # A tiny local payload, an isolated home, and a failed last rename.
        with TemporaryDirectory() as tmp:
            home = Path(tmp)
            env = dict(HOME=tmp, PATH=f"{tmp}:/usr/bin:/bin")
            root = home / ".local/opt/webapps-shell"
            desktop = home / ".local/share/applications/webapps-shell.desktop"
            mime = home / ".local/share/mime/packages/webapps-shell.xml"
            link = home / ".local/bin/webapps-shell"
            script = self.linux_setup(home)
            move = home / "mv"
            move.write_text("""#!/bin/sh
case "$2" in
    */.webapps-update/new/webapps-shell) exit 77;;
    */.webapps-update/old/icon.png) if [ -f "$HOME/interrupt" ]; then exit 78; fi;;
esac
exec /bin/mv "$@"
""")
            move.chmod(0o700)

            def install(expect, *args):
                result = subprocess.run(["sh", script, "--yes", *args], env=env, capture_output=True, timeout=15)
                self.assertEqual(result.returncode, expect, result.stderr)
                self.assertEqual((root / ".webapps-update").exists(), expect == 78)

            install(2, "--dir")
            install(2, "--dir=")
            install(77)
            for path in (desktop, mime, link, root / ".webapps-install"):
                self.assertFalse(os.path.lexists(path), path)
            move.rename(home / "disabled")
            install(0)
            (home / "disabled").rename(move)
            desktop.write_text(desktop.read_text().replace("Name=WebApps", "Name=Office"))
            original = mime.read_text()
            custom = original + "<!-- keep my changes -->\n"
            mime.write_text(custom)
            install(1)
            self.assertEqual(mime.read_text(), custom)
            mime.write_text(original)
            old = {p: p.read_bytes() for p in (desktop, mime, root / ".webapps-install")}
            install(77)
            self.assertEqual(old, {p: p.read_bytes() for p in old})
            self.assertEqual(os.readlink(link), str(root / "webapps-shell"))
            # Recovery itself may be interrupted. The following invocation
            # must restore the original tree before trying to update it.
            (home / "interrupt").touch()
            install(78)
            self.assertFalse((root / "webapps-shell").exists())
            move.rename(home / "disabled")
            install(0)
            self.assertIn("Name=Office", desktop.read_text())

            # An older updater could have saved a shared MIME file and
            # published its own before stopping. Recovery must keep the original.
            tx = root / ".webapps-update"
            (tx / "old").mkdir(parents=True)
            (tx / "new").mkdir()
            (tx / "publishing").touch()
            (tx / "path").write_text(f"{root}\n")
            (tx / "menu-paths").write_text(f"{desktop}\n{mime}\n{link}\n")
            for name in ("webapps-shell", "icon.png", "uninstall.sh"):
                shutil.copy2(root / name, tx / "old" / name)
            shutil.copy2(desktop, tx / "old/desktop")
            (tx / "old/mime").write_text(custom)
            (tx / "new/mime").write_text(original)
            install(1)
            self.assertEqual(mime.read_text(), custom)
            self.assertTrue((root / "webapps-shell").exists())
            mime.write_text(original)
            install(0, "--uninstall")
            for path in (root, desktop, mime, link):
                self.assertFalse(os.path.lexists(path), path)


if __name__ == "__main__":
    unittest.main()
