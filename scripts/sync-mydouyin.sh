#!/usr/bin/env bash
# Copies the packages listed in VENDORED.md from a MyDouyin checkout again,
# changing only their import paths. Run go build and go test afterwards:
# what breaks is in the adapters.
set -euo pipefail
src=${1:?usage: sync-mydouyin.sh <path to MyDouyin>}
here=$(cd "$(dirname "$0")/.." && pwd)
for pkg in bili dy sign media netproxy; do
	rm -f "$here/internal/$pkg"/*.go
	for f in "$src/internal/$pkg"/*.go; do
		case "$pkg:$f" in
		media:*_test.go | netproxy:*_test.go) continue ;; # their tests need MyDouyin's testdata
		esac
		sed 's#"douyin/internal/#"myvideo/internal/#g' "$f" >"$here/internal/$pkg/$(basename "$f")"
	done
done
echo "synced from $src ($(git -C "$src" rev-parse --short HEAD 2>/dev/null || echo unknown))"
