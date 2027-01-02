#!/usr/bin/env bash
# Adds a track to the game: scripts/add-music.sh <situation> <audio file>. See src/music/README.md.
set -euo pipefail
cd_to="$(cd "$(dirname "$0")/.." && pwd)/src/music"
situation="${1:-}" file="${2:-}"
case "$situation" in
  menu | explore | station | planet | jump | fight | ambush | battle) ;;
  *) echo "Usage: $0 menu|explore|station|planet|jump|fight|ambush|battle <audio file>" >&2; exit 2 ;;
esac
[ -f "$file" ] || { echo "No such file: $file" >&2; exit 2; }
name="$(basename "${file%.*}" | tr '[:upper:]' '[:lower:]' | sed 's/[^a-z0-9]\{1,\}/-/g; s/^-//; s/-$//')"
out="$cd_to/$situation-${name:-track}.mp3"
# The same loudness for every track, and nothing of what the file says about its maker's computer.
ffmpeg -hide_banner -loglevel error -y -i "$file" -vn -map_metadata -1 -af loudnorm=I=-18:TP=-2:LRA=11 -ar 44100 -ac 2 -c:a libmp3lame -q:a 4 "$out"
echo "$out ($(du -h "$out" | cut -f1)). Add its source and licence to src/music/README.md."
