#!/usr/bin/env bash
# Gathers a release's files in a folder, with their SHA-256 sums, from what
# mygo build made for every platform and darwin/universal:
#   scripts/package.sh [output folder, dist]
# It adds what mygo build does not make: the portable Windows zips, the
# macOS zip and the AppImages (scripts/appimage.sh). It needs macOS (ditto
# keeps the app's signature) and mksquashfs.
set -euo pipefail
cd "$(dirname "$0")/.."
out=${1:-dist}
version=$(sed -n 's/^ *"version": *"\(.*\)",*$/\1/p' mygo.json)
if [ -e "$out" ] && [ -n "$(ls -A "$out")" ]; then
	echo "$out is not empty" >&2
	exit 1
fi
mkdir -p "$out"
out=$(cd "$out" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
build=build.noindex

for arch in amd64 arm64; do
	cp "$build/darwin-$arch/myvideo-$version-$arch.dmg" \
		"$build/windows-$arch/myvideo-setup-$version-$arch.exe" \
		"$build/linux-$arch/myvideo-$version-linux-$arch.tar.gz" \
		"$build/linux-$arch/myvideo_${version}_$arch.deb" "$out/"

	# portable.txt is what has the app keep its data beside it
	# (internal/app/portable.go).
	dir=$work/$arch/MyVideo
	mkdir -p "$dir"
	cp "$build/windows-$arch/MyVideo.exe" "$build/windows-$arch/icon.png" packaging/portable.txt LICENSE NOTICE "$dir/"
	(cd "$work/$arch" && zip -qrX "$out/myvideo-$version-windows-$arch-portable.zip" MyVideo)

	scripts/appimage.sh "$arch" "$out"
done
cp "$build/linux-amd64/myvideo-$version-1.x86_64.rpm" "$build/linux-arm64/myvideo-$version-1.aarch64.rpm" "$out/"

cp "$build/darwin-universal/myvideo-$version.dmg" "$out/myvideo-$version-universal.dmg"
ditto -c -k --sequesterRsrc --keepParent "$build/darwin-universal/MyVideo.app" "$out/myvideo-$version-macos-universal.zip"

cd "$out"
shasum -a 256 -- * >"$work/sums"
mv "$work/sums" SHA256SUMS
cat SHA256SUMS
