#!/bin/sh
# Set the app up with Docker as docs/install.md says, create the first account and reset its password: dev/test-compose.sh
# Needs Docker with Compose and a free port 8080. It fetches what the docs name, which is the compose file of the branch
# main and the image of the latest release: this is what somebody gets who follows the docs today, not the commit at hand.
set -eu
docs=$(realpath "$(dirname "$0")/../docs")
cd "$(mktemp -d)"
lines=$PWD

# The lines of the docs themselves are run, so that what is written there is what is tested here.
block() {
  awk -v want="$2" '/^<!-- tested: /{name=$3} /^```/{if(inside){inside=0;name=""}else if(name==want){inside=1;next}} inside' "$docs/$1" > "$lines/$2.sh"
  [ -s "$lines/$2.sh" ] || { echo "no block \"$2\" in $docs/$1" >&2; exit 1; }
}
fail() { echo "$*" >&2; docker compose logs >&2 || true; exit 1; }
healthy() {
  for _ in $(seq 60); do docker compose exec -T fit-for-duty /fit-for-duty healthcheck 2>/dev/null && return; sleep 1; done
  fail "the container does not become healthy"
}
code() { curl -s -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -d "{\"user\":\"morgan\",\"password\":\"$2\"}" "http://localhost:8080/api/$1"; }
expect() { [ "$2" = "$3" ] || fail "$1: got $2, expected $3"; }

block install.md compose
set -x
. "$lines/compose.sh" # in this shell: the lines change into the new folder, and the rest happens there
set +x
trap 'docker compose down >/dev/null 2>&1 || true' EXIT
healthy
expect "the settings are for their owner alone" "$(stat -c %a .env)" 600
expect "the page" "$(curl -s -o /dev/null -w '%{http_code}' http://localhost:8080/)" 200
expect "the first account" "$(code setup 'a long password')" 204
expect "a second first account" "$(code setup 'a long password')" 409
# The diary is a file beside the compose file and belongs to the user the compose file names.
expect "the owner of the diary" "$(stat -c %u:%g config/fit-for-duty.db)" 1000:1000

# It is still there after the container was removed and made anew.
docker compose down
docker compose up -d
healthy
expect "signing in after a new container" "$(code login 'a long password')" 204

# An admin who forgot the only password is helped as docs/accounts.md says, at a terminal as that person would be.
block accounts.md reset
script -qec "sh -eux $lines/reset.sh" /dev/null | tr -d '\r' > "$lines/reset.out"
password=$(grep -o 'for morgan: .*' "$lines/reset.out" | cut -d' ' -f3)
[ ${#password} -eq 20 ] || fail "no password in: $(cat "$lines/reset.out")"
expect "the old password" "$(code login 'a long password')" 401
expect "the new password" "$(code login "$password")" 204
echo "ok: docker compose"
