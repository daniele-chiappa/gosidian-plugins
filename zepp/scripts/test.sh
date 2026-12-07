#!/bin/sh
# test.sh [go test flags]: vet, gofmt and the tests of the plugin, with the
# race detector, in golang:alpine; then the page's types, tests and build,
# in the Node of the Dockerfile. The Go tests need neither ZeppBridge nor
# the network: the test binary stands in for zeppbridge-mcp and
# zeppbridge-cli. GOCACHE_DIR and GOPATH_DIR keep Go's caches between
# runs; the files are handed back to the caller's uid.
# SRC_MOUNT names a docker volume that holds this folder, for a caller that
# is itself a container beside the daemon (the Gitea runner's job), where
# a bind mount of $PWD would be a path of the daemon's host.
set -eu
cd "$(dirname "$0")/.."
CPUS=$(nproc)
[ "$CPUS" -gt 8 ] && CPUS=8
CACHE=${GOCACHE_DIR:-}
GPATH=${GOPATH_DIR:-}
docker run --rm --cpus="$CPUS" --network "${TEST_NETWORK:-bridge}" -v "${SRC_MOUNT:-$PWD}:/src" -w /src \
  ${CACHE:+-v "$CACHE:/cache" -e GOCACHE=/cache} ${GPATH:+-v "$GPATH:/gopath" -e GOPATH=/gopath} \
  -e CGO_ENABLED=1 -e OWNER="$(id -u):$(id -g)" \
  golang:1.27-alpine sh -c "apk add -q gcc musl-dev >/dev/null &&
    go vet . && test -z \"\$(gofmt -l .)\" && go test -race -count=1 $* .; rc=\$?; chown -R \$OWNER /src ${CACHE:+/cache} ${GPATH:+/gopath}; exit \$rc"
NODE=$(awk '$1 == "FROM" { for (i = 2; i <= NF; i++) if ($i ~ /^node:/) { print $i; exit } }' Dockerfile)
# No install scripts: none of the page's packages needs one.
docker run --rm --cpus="$CPUS" -v "${SRC_MOUNT:-$PWD}:/src" -w /src/web -e OWNER="$(id -u):$(id -g)" "$NODE" sh -c \
  "npm ci --ignore-scripts --no-audit --no-fund >/dev/null && npx tsc -p . && npx vitest run && npm run build; rc=\$?; chown -R \$OWNER /src/web; exit \$rc"
