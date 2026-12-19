#!/bin/sh
# Regenerate docs/demo.gif: a short scripted session (follow, diff, edit list,
# stage summary) drawn as a terminal would.
# Needs Go, Python 3 with Pillow, the DejaVu Sans Mono fonts, and ffmpeg.
set -eu
cd "$(dirname "$0")/../.."
theme=${1:-neon}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go run ./tools/demoreel -theme "$theme" -out "$tmp" > "$tmp/list.txt"
: > "$tmp/concat.txt"
last=""
while read -r name ms bg; do
	python3 tools/themeshots/render.py "$tmp/$name.ansi" "$tmp/$name.png" "$bg"
	printf "file '%s'\nduration %s\n" "$tmp/$name.png" "$(awk "BEGIN{print $ms/1000}")" >> "$tmp/concat.txt"
	last="$tmp/$name.png"
done < "$tmp/list.txt"
# The concat demuxer drops the last duration unless the last file is repeated.
printf "file '%s'\n" "$last" >> "$tmp/concat.txt"
ffmpeg -loglevel error -y -f concat -safe 0 -i "$tmp/concat.txt" \
	-vf "scale=1200:-1:flags=lanczos,split[a][b];[a]palettegen=max_colors=128:stats_mode=diff[p];[b][p]paletteuse=dither=none" \
	-loop 0 docs/demo.gif
echo docs/demo.gif
