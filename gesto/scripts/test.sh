#!/bin/sh
# test.sh [go test flags]: the plugin's tests, on a stand-in for the gesto
# command (testdata/fake-gesto). GOCACHE_DIR and GOPATH_DIR keep Go's caches
# between runs; the files are handed back to the caller's uid.
set -eu
cd "$(dirname "$0")/.."
CACHE=${GOCACHE_DIR:-}
GPATH=${GOPATH_DIR:-}
docker run --rm -v "${SRC_MOUNT:-$PWD}:/src" -w /src \
  ${CACHE:+-v "$CACHE:/cache" -e GOCACHE=/cache} ${GPATH:+-v "$GPATH:/gopath" -e GOPATH=/gopath} \
  -e CGO_ENABLED=1 -e OWNER="$(id -u):$(id -g)" \
  golang:1.27-alpine sh -c "apk add -q gcc musl-dev >/dev/null &&
    go vet . && test -z \"\$(gofmt -l .)\" && go test -race -count=1 $* .; rc=\$?; chown -R \$OWNER /src ${CACHE:+/cache} ${GPATH:+/gopath}; exit \$rc"
