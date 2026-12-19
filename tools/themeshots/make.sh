#!/bin/sh
# Regenerate docs/themes/*.png: one frame per theme, drawn as a terminal would.
# Needs Go, Python 3 with Pillow, and the DejaVu Sans Mono fonts.
set -eu
cd "$(dirname "$0")/../.."
out=docs/themes
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go run ./tools/themeshots -out "$tmp" | while read -r name bg; do
	python3 tools/themeshots/render.py "$tmp/$name.ansi" "$out/$name.png" "$bg"
	echo "$out/$name.png"
done
