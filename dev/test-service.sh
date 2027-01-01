#!/bin/sh
# Install an archive as docs/install.md says and ask the service for its health: dev/test-service.sh ARCHIVE
# Needs systemd and root through sudo, and leaves the service installed: for a throwaway machine such as a CI runner.
set -eu
archive=$(realpath "$1")
docs=$(realpath "$(dirname "$0")/../docs/install.md")
cd "$(mktemp -d)"
tar -xzf "$archive"
cd fit-for-duty-linux-*

# The lines of the docs themselves are run, so that what is written there is what is tested here.
block() {
  awk -v want="$1" '/^<!-- tested: /{name=$3} /^```/{if(inside){inside=0;name=""}else if(name==want){inside=1;next}} inside' "$docs" > "$1.sh"
  [ -s "$1.sh" ] || { echo "no block \"$1\" in $docs" >&2; exit 1; }
  sed "s/NAME/${ACCOUNT:-morgan}/g" "$1.sh" | sh -eux
}
healthy() { for _ in $(seq 30); do /usr/local/bin/fit-for-duty healthcheck 2>/dev/null && return; sleep 1; done; sudo journalctl -u fit-for-duty --no-pager | tail -20 >&2; return 1; }

block install
block start
healthy

# It runs as a user of its own, keeps the diary where the docs say, lets the first visitor create the first account,
# and comes back after a restart with that account and nobody else's.
owner=$(ps -o user= -p "$(systemctl show -p MainPID --value fit-for-duty)")
[ -n "$owner" ] && [ "$owner" != root ] || { echo "the service runs as \"$owner\"" >&2; exit 1; }
sudo test -f /var/lib/fit-for-duty/fit-for-duty.db
post() { curl -fsS -o /dev/null -H 'Content-Type: application/json' -d "{\"user\":\"$2\",\"password\":\"$3\"}" "http://127.0.0.1:8080/api/$1"; }
post setup morgan 'a long password'
post login morgan 'a long password'
sudo systemctl restart fit-for-duty
healthy
post login morgan 'a long password'
if post setup eve 'a long password' 2>/dev/null; then echo "a first account was created twice" >&2; exit 1; fi

# An admin who forgot the only password is helped on the command line, as the docs say.
block reset > reset.out
healthy
password=$(grep -o 'for morgan: .*' reset.out | cut -d' ' -f3)
[ ${#password} -eq 20 ] || { echo "no password in: $(cat reset.out)" >&2; exit 1; }
if post login morgan 'a long password' 2>/dev/null; then echo "the old password still works" >&2; exit 1; fi
post login morgan "$password" || { sudo journalctl -u fit-for-duty --no-pager -n 20 >&2; exit 1; }
post setup morgan 'a long password' 2>/dev/null && { echo "reset opened the setup" >&2; exit 1; } || true
echo "ok: service, as $owner"
