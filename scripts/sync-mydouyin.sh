#!/usr/bin/env bash
# Copies the packages listed in VENDORED.md from a MyDouyin checkout again,
# changing only their import paths. Run go build and go test afterwards:
# what breaks is in the adapters. internal/media is not among them: it has
# gone its own way since (VENDORED.md).
set -euo pipefail
src=${1:?usage: sync-mydouyin.sh <path to MyDouyin>}
here=$(cd "$(dirname "$0")/.." && pwd)
for pkg in bili dy sign netproxy; do
	rm -f "$here/internal/$pkg"/*.go
	for f in "$src/internal/$pkg"/*.go; do
		case "$pkg:$f" in
		netproxy:*_test.go) continue ;; # its tests need MyDouyin's testdata
		esac
		sed 's#"douyin/internal/#"myvideo/internal/#g' "$f" >"$here/internal/$pkg/$(basename "$f")"
	done
done
echo "synced from $src ($(git -C "$src" rev-parse --short HEAD 2>/dev/null || echo unknown))"
