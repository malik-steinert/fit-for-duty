#!/bin/sh
# The one gate for every change. Runs the same way by hand and in CI, and leaves the tested binary as ./fit-for-duty.
set -eu
cd "$(dirname "$0")"

(cd ui && npm ci --ignore-scripts --no-fund --no-audit && npm audit --audit-level=high && npm test && npm run build)
dev/licenses.py --check # what the binary is made of, see THIRD_PARTY_LICENSES.md
dev/notes.py --check # what a release will say, see CHANGELOG.md

unformatted=$(gofmt -l .)
[ -z "$unformatted" ] || { echo "gofmt: $unformatted" >&2; exit 1; }
go mod verify
go vet ./...
go test -count=1 ./...
# The other databases need a server: dev/test-databases.sh start
for kind in mariadb mysql postgres; do
  eval "server=\${FFD_TEST_$(echo $kind | tr a-z A-Z):-}"
  if [ -n "$server" ]; then
    echo "$kind"; FFD_TEST_DB=$kind go test -count=1 ./...
  else
    echo "SKIPPED: no $kind server, required before a release"
  fi
done
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
for arch in amd64 arm64; do CGO_ENABLED=0 GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "fit-for-duty-$arch" .; done
ln -sf "fit-for-duty-$(go env GOARCH)" fit-for-duty
echo "ok: ./fit-for-duty"
