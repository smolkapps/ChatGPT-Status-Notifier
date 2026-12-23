#!/bin/bash
# Regenerates every shipped icon from icons/source_glyph.png. Requires ImageMagick 7.
#   toolbar_{light,dark}_N.png  Firefox theme_icons: solid bubble and heavier knot,
#                               because the source hairlines fade out at 16px.
#   iconN.png                   the same art on a light tile, for places that
#                               cannot switch icon by theme (about:addons, Edge).
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
src=icons/source_glyph.png

# White-on-black coverage mask: thicken strokes, then fill the speech bubble.
magick "$src" -alpha extract -morphology Dilate Disk:9 \
  -fill white -draw 'color 690,240 floodfill' "$tmp/mask.png"
for size in 16 32 64; do
  for tone in light:#f9f9fb dark:#0f0f0f; do
    magick "$tmp/mask.png" -resize "${size}x${size}" "$tmp/m.png"
    magick -size "${size}x${size}" "xc:${tone#*:}" "$tmp/m.png" -alpha off \
      -compose CopyOpacity -composite -strip "PNG32:icons/toolbar_${tone%%:*}_${size}.png"
  done
done

magick -size 1024x1024 xc:'#0f0f0f' "$tmp/mask.png" -alpha off -compose CopyOpacity -composite "$tmp/glyph.png"
magick -size 1024x1024 xc:none -fill '#f9f9fb' -draw 'roundrectangle 0,0 1023,1023 180,180' \
  \( "$tmp/glyph.png" -resize 860x860 \) -gravity center -compose over -composite "$tmp/tile.png"
for size in 48 128 1024; do
  magick "$tmp/tile.png" -resize "${size}x${size}" -strip "PNG32:icons/icon${size}.png"
  cp "icons/icon${size}.png" edge-build/icons/
done
