#!/usr/bin/env bash
# Updates the server and the website on the machine that runs them, and goes back to the version
# before if the new one is not healthy within 2 minutes. See "Updating" in docs/DEPLOYMENT.md.
set -euo pipefail

service=voidwright-server
health=${VOIDWRIGHT_HEALTH:-http://127.0.0.1:8080/healthz}
patience=${VOIDWRIGHT_PATIENCE:-120} # seconds the new version has to become healthy
pause=${VOIDWRIGHT_PAUSE:-3}         # seconds between two looks at it

say() { printf '\n== %s\n' "$*"; }

# Three good answers in a row, as a server that keeps crashing can answer once in between.
healthy() {
  local good=0 end=$((SECONDS + patience))
  while ((SECONDS < end)); do
    if curl -fsS -m 5 -o /dev/null "$health" 2>/dev/null; then good=$((good + 1)); else good=0; fi
    if ((good >= 3)); then return 0; fi
    sleep "$pause"
  done
  return 1
}

# The folder itself stays, in case the web server holds on to it.
restore_website() {
  [[ -d .previous/dist ]] || return 0
  mkdir -p dist
  find dist -mindepth 1 -delete
  cp -a .previous/dist/. dist/
}

# In a function, so that bash has read all of it before git replaces this file.
main() {
  cd "$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")/.."
  mkdir -p .previous
  exec 9>.previous/lock
  flock -n 9 || { echo "Another update is running."; exit 1; }

  local container before=""
  container=$(docker compose ps -q "$service" 2>/dev/null || true)
  if [[ -n $container ]]; then
    before=$(docker inspect --format '{{.Image}}' "$container")
    docker tag "$before" "$service:previous"
    cp docker-compose.yml .previous/docker-compose.yml
    printf 'services:\n  %s:\n    image: %s:previous\n' "$service" "$service" >.previous/image.yml
  fi
  rm -rf .previous/dist
  if [[ -d dist ]]; then cp -a dist .previous/dist; fi

  say "Getting the latest version"
  git pull --ff-only
  # Everything that can go wrong without touching the running server comes first.
  docker compose config -q
  say "Building the server"
  docker compose build "$service"
  say "Building the website"
  if ! { npm ci && npm run build; }; then
    restore_website
    say "The website could not be built. Nothing has changed: the version from before is still running."
    exit 1
  fi

  say "Starting the new version"
  if docker compose up -d && healthy; then
    say "Done. Version $(git rev-parse --short HEAD) is running."
    return 0
  fi

  say "The new version is not healthy. These are its last words:"
  docker compose logs --no-color --tail 20 "$service" || true
  if [[ -z $before ]]; then
    say "There is no version from before to go back to."
    exit 1
  fi
  say "Going back to the version from before"
  restore_website
  docker compose --project-directory . -f .previous/docker-compose.yml -f .previous/image.yml up -d --no-build
  if healthy; then
    say "The version from before is running again. Running this command once more tries the new one again."
  else
    say "The version from before is not healthy either. Look at: docker compose logs $service"
  fi
  exit 1
}

main "$@"
