#!/usr/bin/env bash
# Runs scripts/voidwright-update.sh in a folder of its own with stand-ins for docker, npm, git and curl.
set -euo pipefail
script=$(readlink -f "$(dirname "$0")/../scripts/voidwright-update.sh")
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
mkdir -p "$dir/bin"

cat >"$dir/bin/docker" <<'SH'
#!/usr/bin/env bash
echo "docker $*" >>"$LOG"
case "$*" in
  'compose ps -q'*) echo container ;;
  inspect*) echo sha256:old ;;
  'compose config -q') [[ $CASE != settings ]] ;;
  *'.previous/image.yml up'*) echo old >"$STATE" ;;
  'compose up -d') echo new >"$STATE" ;;
esac
SH
cat >"$dir/bin/npm" <<'SH'
#!/usr/bin/env bash
if [[ $* == 'run build' ]]; then
  echo new >dist/index.html
  echo new >dist/added.js
  [[ $CASE != website ]]
fi
SH
cat >"$dir/bin/git" <<'SH'
#!/usr/bin/env bash
if [[ $1 == pull ]]; then echo new >docker-compose.yml; else echo abc123; fi
SH
cat >"$dir/bin/curl" <<'SH'
#!/usr/bin/env bash
[[ $(cat "$STATE") == old || $CASE == good ]]
SH
chmod +x "$dir"/bin/*

# run <case> <exit code> <what runs afterwards> <what the website is>
run() {
  local at="$dir/$1" code=0
  mkdir -p "$at/scripts" "$at/dist"
  cp "$script" "$at/scripts/"
  echo old | tee "$at/dist/index.html" "$at/docker-compose.yml" "$at/state" >/dev/null
  CASE=$1 LOG=$at/log STATE=$at/state PATH="$dir/bin:$PATH" VOIDWRIGHT_PATIENCE=2 VOIDWRIGHT_PAUSE=0.2 \
    bash "$at/scripts/voidwright-update.sh" >"$at/out" 2>&1 || code=$?
  local got="$code $(cat "$at/state") $(cat "$at/dist/index.html")"
  if [[ $got != "$2 $3 $4" ]]; then
    echo "FAIL $1: got '$got', want '$2 $3 $4'"
    cat "$at/out" "$at/log"
    exit 1
  fi
  echo "ok $1"
}

run good 0 new new
run unhealthy 1 old old
[[ ! -e $dir/unhealthy/dist/added.js && $(cat "$dir/unhealthy/.previous/docker-compose.yml") == old ]]
run website 1 old old
run settings 1 old old
if grep -q 'up -d' "$dir/website/log" "$dir/settings/log"; then echo "FAIL: the running server was touched"; exit 1; fi
