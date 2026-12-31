#!/usr/bin/env bash
# Builds the installers of a distribution of ytre into dist/, or, with APP, an app's own installers. Each installs
# the distribution, or updates the one already there, the one app the person opens; an app's own installer carries the
# app too, which the distribution adds to the apps it has as it starts, and opens it once installed where it can (Windows):
#   <name>.dmg                                              (macOS, drag <name>.app to Applications)
#   <file>-<version>-macos-universal.pkg                    (macOS with APP, pkgbuild + productbuild)
#   <file>-<version>-windows-{x64,arm64}-setup.exe          (Inno Setup, run under wine in Docker)
#   <file>-<version>-linux-{amd64,arm64}.run                (self-extracting shell script)
#   <file>-<version>-windows-{x64,arm64}.msix               (msix: the Windows package, for the Microsoft Store)
#   <file>-<version>-raspberrypi.img.xz                     (raspberrypi: what goes on a Raspberry Pi's memory card)
# <file> and <version> are the distribution's download stem and VERSION, or the app's id and version. Runs on macOS with
# Go, python3, the Xcode command line tools (lipo, hdiutil, pkgbuild, productbuild, iconutil, sips, codesign and
# osacompile) and Docker; windows and linux also run on Linux with Go, python3 and Docker, with the icons made on macOS
# (the icons target).
#
#   installers/build.sh                    all three
#   installers/build.sh macos linux        only those
#   installers/build.sh program            the program alone, for GOOS and GOARCH or this computer: a server's
#   installers/build.sh msix               the Windows packages, unsigned: the Microsoft Store signs what it distributes.
#                                          It needs VERSION, of three parts and the first not 0
#   installers/build.sh raspberrypi        the card of a 64-bit Raspberry Pi (Docker on an arm64 computer)
#   installers/build.sh icons              icon.ico and the PNG icons into ICONS, from its icon.svg (macOS)
# Environment:
#   DISTRIBUTION    the folder of the distribution to build, such as distributions/webapps.sh: its identity.json has
#              every name that is installed, and its icon/ the icons. Without one, the names are ytre's own
#   ENROLL_FILE     optional absolute external path to public installer enrollment settings
#   APP        an app's folder, as the program's install command takes it: the installers carry it in apps/ beside the
#              program and are named after it, at its version
#   VERSION    the distribution's own (0.1.0)
#   ICONS      a folder with icon.svg (macOS) or icon-256.png and icon.ico (without sips), in place of its icon/
#   INNO_IMAGE (the Inno Setup image, pinned), SRC (the Go source to build, default: this repository), DIST (dist/)
# For a signed, notarized macOS download:
#   MAC_SIGN            a "Developer ID Application: …" identity in the keychain (name or SHA-1) for the app and image
#   MAC_INSTALLER_SIGN  a "Developer ID Installer: …" identity for the package (only with APP)
#   MAC_NOTARY          a notarytool profile in the keychain (xcrun notarytool store-credentials NAME …)
# Without these, the ad hoc app is for testing on the Mac that built it.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
HERE="$ROOT/installers"
DIST="${DIST:-$ROOT/dist}"
SRC="${SRC:-$ROOT}"
INNO_IMAGE="${INNO_IMAGE:-amake/innosetup@sha256:26a5d82c288fb243aacb5919e528fe3a35a11ec510cbcd79131b32d2c28a2d19}"
APP="${APP:-}"
TARGETS=("$@")
[ ${#TARGETS[@]} -gt 0 ] || TARGETS=(macos windows linux)

# What is installed is the distribution, whichever installer it is: its name, its bundle, its folder and its menu entries
# are the same, so an installer updates the one already there. Its icon opens it; an app's installer opens the app in
# it once installed (FIRST). CARRIES says in the installers' words what it carries.
DISTRIBUTION="${DISTRIBUTION:-}"
if [ -n "$DISTRIBUTION" ]; then DISTRIBUTION="$(cd "$DISTRIBUTION" && pwd)"; fi
identity() { python3 -I "$HERE/identity.py" "$@" "$DISTRIBUTION"; }
NAME="$(identity get name)" PROGRAM="$(identity get program)" WINDOW="$(identity get window)" BUNDLE="$(identity get bundle)"
VERSION="${VERSION:-0.1.0}"
FILE="$(identity get stem)" FILE_VERSION="$VERSION" FIRST=open CARRIES="" APP_NAME="$NAME"
ICONS="${ICONS:-${DISTRIBUTION:-$HERE}/icon}"
SVG="$ICONS/icon.svg"
[[ "$VERSION" =~ ^[A-Za-z0-9][A-Za-z0-9._+-]{0,62}$ && "$VERSION" != *. ]] || { echo "Invalid version" >&2; exit 2; }
MAC_SIGN="${MAC_SIGN:-}" MAC_INSTALLER_SIGN="${MAC_INSTALLER_SIGN:-}" MAC_NOTARY="${MAC_NOTARY:-}"
if [[ -z "$MAC_SIGN" && ( -n "$MAC_INSTALLER_SIGN" || -n "$MAC_NOTARY" ) ]]; then
	echo "MAC_INSTALLER_SIGN and MAC_NOTARY require MAC_SIGN" >&2
	exit 2
fi
if [[ -n "$APP" && -n "$MAC_NOTARY" && -z "$MAC_INSTALLER_SIGN" ]]; then
	echo "Notarizing a package with APP also requires MAC_INSTALLER_SIGN" >&2
	exit 2
fi
WORK="$(mktemp -d "${TMPDIR:-/tmp}/ytre-installers.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT
REPLACED=()
if [ -n "${ENROLL_FILE:-}" ]; then
	# Validate and snapshot once for all architectures before staging or signing anything.
	app="$APP"
	if [[ -n "$app" && "$app" != /* ]]; then app="$PWD/$app"; fi
	(cd "$SRC" && GOOS= GOARCH= go run ./installers/enroll.go "$WORK" "$ROOT" "$app")
	unset ENROLL_FILE
	REPLACED=("internal/shell/enroll.empty=$WORK/enroll.json")
fi
python3 -I "$HERE/identity.py" overlay "$WORK/overlay.json" "$DISTRIBUTION" ${REPLACED[@]+"${REPLACED[@]}"}
if [ -n "$DISTRIBUTION" ]; then (cd "$SRC" && GOOS= GOARCH= go run ./installers/identity.go "$DISTRIBUTION/identity.json"); fi
if [ -n "$APP" ]; then
	# Only the checked id and version enter filenames or executable templates. The display name stays in app.json.
	python3 "$HERE/stage.py" "$APP" "$WORK" >"$WORK/metadata"
	{ read -r FILE; read -r FILE_VERSION; } <"$WORK/metadata"
	FIRST="open -app $FILE"
	CARRIES="$FILE"
	APP_NAME="$FILE"
fi
# The program carries the licenses of what it is built from (internal/shell/page/notices.txt): never an old list.
if [ "$SRC" = "$ROOT" ]; then python3 -I "$HERE/notices.py" --check; fi
mkdir -p "$DIST"

say() { printf '\n== %s\n' "$*"; }

# fill TEMPLATE OUT KEY=VALUE...: the template with each @KEY@ replaced by its value, and by the identity's, as it is.
fill() {
	local src="$1" out="$2"
	shift 2
	python3 -I "$HERE/identity.py" fill "$src" "$out" "$DISTRIBUTION" "$@"
}

# gobuild GOOS GOARCH OUT [LDFLAG] [PACKAGE]: the program, or the one in PACKAGE such as the launcher, with the
# distribution's names and icons compiled into it
gobuild() {
	(cd "$SRC" && CGO_ENABLED=0 GOOS="$1" GOARCH="$2" go build -overlay "$WORK/overlay.json" -trimpath -ldflags "-s -w ${4:-}" -o "$3" "${5:-./cmd/ytre}")
}

LAUNCHER=./installers/launcher # what opens the program: the Start menu's, the Dock's and the applications menu's

# ship DIR: the app, in DIR/apps/<its id>, where the program installs it from when it opens.
ship() {
	[ -n "$APP" ] || return 0
	cp -R "$WORK/apps" "$WORK/carried-files" "$1/"
}

# Icons, from the SVG (macOS's sips draws SVG); without sips, the Windows and Linux ones kept in ICONS.
png() { sips -z "$2" "$2" "$1" --out "$3" >/dev/null; }
if command -v sips >/dev/null; then
	say "Icons"
	sips -s format png "$SVG" --out "$WORK/icon-src.png" >/dev/null
	png "$WORK/icon-src.png" 1024 "$WORK/icon-1024.png"
	# The Windows and Linux icons go edge to edge: crop away the macOS-style margin.
	sips -c 824 824 "$WORK/icon-1024.png" --out "$WORK/icon-square.png" >/dev/null
fi

# Windows Vista and later read PNG images in the icon directory.
make_ico() {
	local s sizes=(16 24 32 48 64 256)
	for s in "${sizes[@]}"; do png "$WORK/icon-square.png" "$s" "$WORK/ico-$s.png"; done
	python3 - "$1" "$WORK" "${sizes[@]}" <<'EOF'
from pathlib import Path
from struct import pack
import sys

target, folder = map(Path, sys.argv[1:3])
sizes = list(map(int, sys.argv[3:]))
images = [(folder / f"ico-{s}.png").read_bytes() for s in sizes]
offset = 6 + 16 * len(images)
with target.open("wb") as out:
    out.write(pack("<HHH", 0, 1, len(images)))
    for size, image in zip(sizes, images):
        width = size % 256  # 0 means 256
        out.write(pack("<BBBBHHII", width, width, 0, 0, 1, 32, len(image), offset))
        offset += len(image)
    out.writelines(images)
EOF
}

mac_image() {
	local root="$1" image="$2"
	say "macOS: ${image##*/}"
	# The contents of root become the top level of the image. Add the link only after cleaning and signing the app.
	ln -s /Applications "$root/Applications"
	hdiutil create -volname "$NAME" -fs HFS+ -format UDZO -srcfolder "$root" "$image" >/dev/null
	hdiutil verify "$image" >/dev/null
	if [ -n "$MAC_SIGN" ]; then
		codesign --sign "$MAC_SIGN" --timestamp --identifier "$BUNDLE.dmg" "$image"
		codesign --verify --strict "$image"
	fi
}

mac_package() {
	local root="$1" pkg="$2" page pkgsign=()
	shift 2
	local subs=("$@" "FILE=$FILE")
	say "macOS: package"
	pkgbuild --analyze --root "$root" "$WORK/component.plist" >/dev/null
	# Always in Applications, never where a search for its bundle id finds one: any account can put one somewhere.
	plutil -replace 0.BundleIsRelocatable -bool false "$WORK/component.plist"
	# The installer puts its own in place, with what it carries, even over a newer one.
	plutil -replace 0.BundleIsVersionChecked -bool false "$WORK/component.plist"
	mkdir -p "$WORK/mac-pkgs" "$WORK/mac-res"
	pkgbuild --root "$root" --component-plist "$WORK/component.plist" --identifier "$BUNDLE" \
		--version "$VERSION" --install-location /Applications "$WORK/mac-pkgs/$FILE.pkg" >/dev/null
	fill "$HERE/macos/distribution.xml" "$WORK/distribution.xml" "${subs[@]}"
	for page in welcome conclusion; do fill "$HERE/macos/resources/$page.html" "$WORK/mac-res/$page.html" "${subs[@]}"; done
	[ -z "$MAC_INSTALLER_SIGN" ] || pkgsign=(--sign "$MAC_INSTALLER_SIGN" --timestamp)
	productbuild --distribution "$WORK/distribution.xml" --resources "$WORK/mac-res" \
		--package-path "$WORK/mac-pkgs" ${pkgsign[@]+"${pkgsign[@]}"} "$pkg" >/dev/null
}

build_macos() {
	# The identities and the notary's profile are checked before anything is built, so a release fails at once.
	local sign=(--force --sign -) id
	if [ -n "$MAC_SIGN" ]; then
		for id in "$MAC_SIGN" "${APP:+$MAC_INSTALLER_SIGN}"; do
			[ -z "$id" ] || security find-identity -v | grep -F -- "$id" >/dev/null ||
				{ echo "No valid signing identity in the keychain: $id" >&2; exit 2; }
		done
		sign=(--force --options runtime --timestamp --sign "$MAC_SIGN")
	fi
	if [ -n "$MAC_NOTARY" ]; then
		xcrun notarytool history --keychain-profile "$MAC_NOTARY" >/dev/null ||
			{ echo "The notary profile $MAC_NOTARY doesn't sign in (xcrun notarytool store-credentials)" >&2; exit 2; }
	fi

	say "macOS: universal binary"
	gobuild darwin arm64 "$WORK/darwin-arm64"
	gobuild darwin amd64 "$WORK/darwin-amd64"
	gobuild darwin arm64 "$WORK/launcher-darwin-arm64" "" "$LAUNCHER"
	gobuild darwin amd64 "$WORK/launcher-darwin-amd64" "" "$LAUNCHER"
	local min
	min="$(for f in "$WORK"/darwin-*; do otool -l "$f" | awk '/minos/ { print $2; exit }'; done | sort -V | tail -1)"

	say "macOS: $NAME.app (macOS $min or later)"
	local root="$WORK/mac-root" app="$WORK/mac-root/$NAME.app"
	mkdir -p "$root"
	# The droplet hands .webapp files and its links to the launcher.
	fill "$HERE/macos/launcher.applescript" "$WORK/launcher.applescript"
	osacompile -o "$app" "$WORK/launcher.applescript"
	rm -rf "$app/Contents/_CodeSignature" "$app/Contents/Resources/droplet.icns" "$app/Contents/Resources/Assets.car"
	mkdir -p "$app/Contents/Helpers"
	lipo -create -output "$app/Contents/Helpers/$PROGRAM" "$WORK/darwin-arm64" "$WORK/darwin-amd64"
	lipo -create -output "$app/Contents/Helpers/$WINDOW" "$WORK/launcher-darwin-arm64" "$WORK/launcher-darwin-amd64"
	# What it carries is in its Resources, where a signed bundle keeps files that aren't code.
	ship "$app/Contents/Resources"
	local subs=("VERSION=$VERSION" "MIN_MACOS=$min")
	fill "$HERE/macos/Info.plist" "$app/Contents/Info.plist" "${subs[@]}"
	plutil -lint "$app/Contents/Info.plist" >/dev/null
	local set="$WORK/AppIcon.iconset" s
	mkdir -p "$set"
	for s in 16 32 128 256 512; do
		png "$WORK/icon-1024.png" "$s" "$set/icon_${s}x${s}.png"
		png "$WORK/icon-1024.png" $((s * 2)) "$set/icon_${s}x${s}@2x.png"
	done
	iconutil -c icns -o "$app/Contents/Resources/AppIcon.icns" "$set"
	xattr -cr "$root"
	# Signed anew for itself, as its Info.plist and files are now: the programs first, then the app (never --deep).
	codesign "${sign[@]}" "$app/Contents/Helpers/$PROGRAM"
	codesign "${sign[@]}" "$app/Contents/Helpers/$WINDOW"
	codesign "${sign[@]}" "$app"
	codesign --verify --strict --deep "$app"

	# Keep the download in WORK until all signing and notarization checks pass.
	local download
	if [ -n "$APP" ]; then
		download="$WORK/$FILE-$FILE_VERSION-macos-universal.pkg"
		mac_package "$root" "$download" "${subs[@]}"
	else
		download="$WORK/$NAME.dmg"
		mac_image "$root" "$download"
	fi
	if [ -n "$MAC_NOTARY" ]; then
		say "macOS: submitting to Apple for notarization (this takes a few minutes)"
		local result status submission rc=0
		xcrun notarytool submit "$download" --keychain-profile "$MAC_NOTARY" --wait --output-format json \
			>"$WORK/notary.json" || rc=$?
		result="$(python3 -c '
import json, sys
r = json.load(open(sys.argv[1]))
print(r.get("status", "").replace(" ", "_"), r.get("id", ""))' "$WORK/notary.json" 2>/dev/null || true)"
		status="${result%% *}" submission="${result#* }"
		if [ "$rc" -ne 0 ] || [ "$status" != Accepted ]; then
			echo "Notarization failed (exit $rc, ${status:-no answer})" >&2
			[ -z "$submission" ] || xcrun notarytool log "$submission" --keychain-profile "$MAC_NOTARY" >&2 || true
			exit 1
		fi
		xcrun stapler staple "$download" >/dev/null
		xcrun stapler validate "$download" >/dev/null
		if [ -n "$APP" ]; then
			spctl --assess --type install --verbose=2 "$download"
		else
			spctl --assess --type open --context context:primary-signature --verbose=2 "$download"
		fi
	elif [ -n "$MAC_SIGN" ]; then
		echo "App signed for local testing only. Set MAC_NOTARY for distribution." >&2
	else
		echo "App signed ad hoc for local testing only" >&2
	fi
	mv "$download" "$DIST/"
	echo "$DIST/${download##*/}"
}

build_windows() {
	local stage="$WORK/win" arch goarch file
	mkdir -p "$stage/out"
	chmod a+rwx "$stage/out" # the image runs Inno Setup as a user of its own, which writes the setups here
	if [ -f "$WORK/icon-square.png" ]; then
		make_ico "$stage/icon.ico"
	else
		cp "$ICONS/icon.ico" "$stage/"
	fi
	cp "$HERE/windows/setup.iss" "$stage/"
	for arch in x64 arm64; do
		goarch=$([ "$arch" = x64 ] && echo amd64 || echo arm64)
		say "Windows $arch: $WINDOW.exe, $PROGRAM.exe and the setup of $NAME"
		mkdir -p "$stage/$arch"
		gobuild windows "$goarch" "$stage/$arch/$PROGRAM.exe"
		# The launcher, without a console window, for the Start menu, links and files.
		gobuild windows "$goarch" "$stage/$arch/$WINDOW.exe" -H=windowsgui "$LAUNCHER"
		cp "$stage/icon.ico" "$stage/$arch/"
		ship "$stage/$arch"
		docker run --rm --platform linux/amd64 -v "$stage:/work" -w /work "$INNO_IMAGE" \
			/Qp "/DArch=$arch" "/DVersion=$VERSION" "/DFileVersion=$FILE_VERSION" "/DStage=$arch" "/DStem=$FILE" \
			"/DFirstArgs=$FIRST" "/DFirstTitle=$APP_NAME" "/DTitle=$NAME" "/DProgram=$PROGRAM" "/DWindow=$WINDOW" \
			"/DSetup=$(identity get setup)" "/DFolder=$(identity get folder)" "/DScheme=$(identity get scheme)" \
			"/DFiles=$(identity get files)" setup.iss
	done
	for file in "$stage"/out/*.exe; do
		cp "$file" "$DIST/"
		echo "$DIST/${file##*/}"
	done
}

build_msix() {
	local arch goarch out
	[ -z "$APP" ] || { echo "The Windows package carries no app" >&2; exit 2; }
	python3 -I "$HERE/msix/pack.py" "$VERSION"
	for arch in x64 arm64; do
		goarch=$([ "$arch" = x64 ] && echo amd64 || echo arm64)
		say "Windows $arch: the package of $NAME"
		gobuild windows "$goarch" "$WORK/msix-$arch.exe"
		gobuild windows "$goarch" "$WORK/msix-$arch-window.exe" -H=windowsgui "$LAUNCHER"
		out="$DIST/$FILE-$VERSION-windows-$arch.msix"
		python3 -I "$HERE/msix/pack.py" "$out" "$arch" "$VERSION" "$WORK/msix-$arch.exe" "$WORK/msix-$arch-window.exe" "$DISTRIBUTION"
	done
}

build_linux() {
	local arch ROOT_OWNED=(--uid 0 --gid 0) # the payload's files as root's: bsdtar's words, and GNU tar's
	if tar --version 2>/dev/null | grep -q GNU; then ROOT_OWNED=(--owner=0 --group=0 --numeric-owner); fi
	if [ -f "$WORK/icon-square.png" ]; then png "$WORK/icon-square.png" 256 "$WORK/icon-256.png"; else cp "$ICONS/icon-256.png" "$WORK/"; fi
	for arch in amd64 arm64; do
		say "Linux $arch: the self-extracting installer of $NAME"
		local payload="$WORK/linux-$arch" run="$DIST/$FILE-$FILE_VERSION-linux-$arch.run"
		mkdir -p "$payload"
		gobuild linux "$arch" "$payload/$PROGRAM"
		gobuild linux "$arch" "$payload/$WINDOW" "" "$LAUNCHER"
		cp "$WORK/icon-256.png" "$payload/icon.png"
		ship "$payload"
		fill "$HERE/linux/installer.sh" "$run" "VERSION=$VERSION" "ARCH=$arch" "FILE=$FILE" \
			"FILE_VERSION=$FILE_VERSION" "CARRIES=$CARRIES"
		(cd "$payload" && COPYFILE_DISABLE=1 tar -czf - --no-xattrs "${ROOT_OWNED[@]}" ./*) >>"$run"
		chmod 755 "$run"
		echo "$run"
	done
}

# The whole system of a Raspberry Pi that runs the program and nothing else, from raspberrypi/ with the names filled in.
build_raspberrypi() {
	[ -z "$APP" ] || { echo "The Raspberry Pi's card carries no app" >&2; exit 2; }
	local src="$HERE/raspberrypi" stage="$WORK/raspberrypi" out="$WORK/raspberrypi-out" name="$FILE-$VERSION-raspberrypi" f
	local host # its name on the network, <host>.local, of letters, digits and dashes
	host="$(tr 'A-Z' 'a-z' <<<"${NAME//[ ._]/-}")"
	say "Raspberry Pi: the card with $NAME"
	mkdir -p "$stage" "$out"
	cp -R "$src/config.yaml" "$src/layer" "$stage/"
	find "$stage" -type f >"$WORK/raspberrypi-files"
	while IFS= read -r f; do
		fill "$f" "$WORK/filled" "HOST=$host"
		cat "$WORK/filled" >"$f" # keeps its mode
	done <"$WORK/raspberrypi-files"
	local lib="$stage/layer/ytre-host.d/customize.overlay/usr/lib/ytre"
	mkdir -p "$lib"
	gobuild linux arm64 "$lib/$PROGRAM"
	chmod 755 "$lib/$PROGRAM"
	docker build -q --platform linux/arm64 -t ytre-raspberrypi "$src" >/dev/null
	docker run --rm --privileged --platform linux/arm64 -v "$stage:/src:ro" -v "$out:/out" -v "$src/make.sh:/make.sh:ro" \
		ytre-raspberrypi /make.sh "$name"
	mv "$out"/* "$DIST/"
	echo "$DIST/$name.img.xz"
}

build_program() {
	local os arch
	os="${GOOS:-$(go env GOOS)}" arch="${GOARCH:-$(go env GOARCH)}"
	say "The program for $os/$arch"
	gobuild "$os" "$arch" "$DIST/$PROGRAM-$os-$arch"
	echo "$DIST/$PROGRAM-$os-$arch"
}

# The Windows and Linux icons, kept in ICONS for a build without sips.
build_icons() {
	mkdir -p "$ICONS"
	make_ico "$ICONS/icon.ico"
	local s
	for s in 44 50 150 256; do png "$WORK/icon-square.png" "$s" "$ICONS/icon-$s.png"; done
	ls "$ICONS"
}

for t in "${TARGETS[@]}"; do
	case "$t" in
	macos | windows | linux | msix | raspberrypi | program | icons) "build_$t" ;;
	*) echo "Unknown target: $t (macos, windows, linux, msix, raspberrypi, program, icons)" >&2; exit 2 ;;
	esac
done
say "Built"
ls -l "$DIST"
