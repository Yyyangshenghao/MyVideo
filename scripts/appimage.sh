#!/usr/bin/env bash
# Makes the AppImage of what mygo build made for linux/<arch>:
#   scripts/appimage.sh <amd64|arm64> <output folder>
# An AppImage is its runtime followed by a squashfs of the app, so this
# needs mksquashfs alone (brew install squashfs; apt install squashfs-tools)
# and runs on macOS as on Linux. GTK 3, WebKitGTK and GStreamer are the
# system's, as for the other Linux packages.
set -euo pipefail
arch=${1:?usage: appimage.sh <amd64|arm64> <output folder>}
out=${2:?usage: appimage.sh <amd64|arm64> <output folder>}
cd "$(dirname "$0")/.."
version=$(sed -n 's/^ *"version": *"\(.*\)",*$/\1/p' mygo.json)
src=build.noindex/linux-$arch

# The runtime, of a dated release, and its SHA-256: change them together.
runtime=20251108
case $arch in
amd64) machine=x86_64 sum=2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d ;;
arm64) machine=aarch64 sum=00cbdfcf917cc6c0ff6d3347d59e0ca1f7f45a6df1a428a0d6d8a78664d87444 ;;
*) echo "no AppImage for $arch" >&2; exit 1 ;;
esac

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
curl -fsSL --retry 3 -o "$work/runtime" \
	"https://github.com/AppImage/type2-runtime/releases/download/$runtime/runtime-$machine"
echo "$sum  $work/runtime" | shasum -a 256 -c - >/dev/null

app=$work/AppDir
mkdir -p "$app/usr/bin"
cp "$src/myvideo" "$src/icon.png" "$app/usr/bin/"
cp "$src/myvideo.desktop" "$src/myvideo.png" "$app/"
ln -s myvideo.png "$app/.DirIcon"
ln -s usr/bin/myvideo "$app/AppRun"
chmod 755 "$app" "$app/usr" "$app/usr/bin" "$app/usr/bin/myvideo"
mksquashfs "$app" "$work/app.squashfs" -root-owned -noappend -no-progress -quiet

mkdir -p "$out"
file=$out/myvideo-$version-$arch.AppImage
cat "$work/runtime" "$work/app.squashfs" >"$file"
chmod 755 "$file"
echo "$file"
