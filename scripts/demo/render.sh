#!/bin/sh
# Renders the landing page's demo videos and posters into docs/assets with
# MotionScript (https://github.com/egoist/motionscript) and ffmpeg.
#
#   sh scripts/demo/render.sh               # all four
#   sh scripts/demo/render.sh dark-mobile   # only demo-dark-mobile.*
set -eu

cd "$(dirname "$0")"
out=../../docs/assets
master=$(mktemp -d)
trap 'rm -rf "$master"' EXIT

# 474 is 7.9s: the link has opened on the Pro.
poster=474

[ $# -gt 0 ] || set -- light dark light-mobile dark-mobile
for n in "$@"; do
  case $n in
    light|dark) comp=$n ;;
    light-mobile) comp=lightMobile ;;
    dark-mobile) comp=darkMobile ;;
    *) echo "unknown video: $n" >&2; exit 1 ;;
  esac
  echo "demo-$n"
  mos render video.tsx --export "$comp" --codec prores --cfr -o "$master/$n.mov" -q
  # mos's own H.264 encoder breaks soft shadows on the dark theme into
  # blocks at this size. aq-mode=3 spends bits on dark flat areas.
  ffmpeg -y -loglevel error -i "$master/$n.mov" \
    -c:v libx264 -preset veryslow -crf 18 \
    -x264-params aq-mode=3:deblock=-1,-1:colorprim=bt709:transfer=bt709:colormatrix=bt709 \
    -pix_fmt yuv420p -movflags +faststart -an "$master/demo-$n.mp4"
  rm "$master/$n.mov"
  mos still video.tsx --export "$comp" --frame $poster --quality 88 -o "$master/demo-$n-poster.jpg" -q
  mv "$master/demo-$n.mp4" "$master/demo-$n-poster.jpg" "$out/"
done
