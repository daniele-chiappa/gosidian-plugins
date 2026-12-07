#!/bin/sh
# test.sh [go test flags]: the plugin's checks (go vet, gofmt) and tests
# (go test -race) in a throwaway container of the Go of its image, beside a
# real ntfy server (access control on: deny-all, a user of the tests and
# its token; attachments on, for the images) and a Mailpit SMTP that asks
# for a user and a password, each in a container of its own on a network
# of theirs. Telegram and gosidian are fakes of the tests. In the end the
# container gives back to the caller's user every file it made.
# NOTIFY_TEST_NO_SERVICES=1 skips the servers (and their tests).
# GOCACHE_DIR and GOPATH_DIR keep Go's caches between runs.
# SRC_MOUNT names a docker volume that holds this folder, for a caller that
# is itself a container beside the daemon (the Gitea runner's job), where
# a bind mount of the folder would be a path of the daemon's host.
#
#   notify/scripts/test.sh
set -eu
DIR=$(cd "$(dirname "$0")/.." && pwd)
# The Go of the stage that builds the binary.
GO=$(awk '$1 == "FROM" { for (i = 2; i <= NF; i++) if ($i ~ /^golang:/) { print $i; exit } }' "$DIR/Dockerfile")
# The images: published at least two weeks before they were pinned.
NTFY_IMAGE=binwiederhier/ntfy:v2.28.0
MAILPIT_IMAGE=axllent/mailpit:v1.31.4
NAME=notify-test-$$
# The CPUs of the tests: the host's, at most 8 (a runner of GitHub has 4).
CPUS=$(nproc)
[ "$CPUS" -gt 8 ] && CPUS=8
CACHE=${GOCACHE_DIR:-}
GPATH=${GOPATH_DIR:-}
cleanup() {
	docker rm -fv "$NAME-go" "$NAME-ntfy" "$NAME-mailpit" >/dev/null 2>&1 || true
	docker network rm "$NAME" >/dev/null 2>&1 || true
}
trap cleanup EXIT
docker network create "$NAME" >/dev/null
# The credentials go to the containers through the environment, never on
# a command line: docker takes the value of a bare -e NAME from its own.
export NOTIFY_TEST_NTFY= NOTIFY_TEST_NTFY_TOKEN= NOTIFY_TEST_SMTP= NOTIFY_TEST_MAILPIT=
export NOTIFY_TEST_SMTP_USER=mailer NOTIFY_TEST_SMTP_PASS=mailpit-test-pass
export NTFY_PASSWORD=ntfy-test-pass MP_SMTP_AUTH="$NOTIFY_TEST_SMTP_USER:$NOTIFY_TEST_SMTP_PASS"
if [ -z "${NOTIFY_TEST_NO_SERVICES:-}" ]; then
	docker run -d --name "$NAME-ntfy" --network "$NAME" --network-alias ntfy \
		-e NTFY_BASE_URL=http://ntfy -e NTFY_LISTEN_HTTP=:80 -e NTFY_AUTH_FILE=/tmp/auth.db -e NTFY_AUTH_DEFAULT_ACCESS=deny-all \
		-e NTFY_ATTACHMENT_CACHE_DIR=/tmp/attachments \
		"$NTFY_IMAGE" serve >/dev/null
	docker run -d --name "$NAME-mailpit" --network "$NAME" --network-alias mailpit \
		-e MP_SMTP_AUTH -e MP_SMTP_AUTH_ALLOW_INSECURE=true \
		"$MAILPIT_IMAGE" >/dev/null
	for i in $(seq 1 60); do
		docker exec "$NAME-ntfy" ntfy user list >/dev/null 2>&1 && break
		sleep 1
	done
	docker exec -e NTFY_PASSWORD "$NAME-ntfy" ntfy user add notify-tests >/dev/null
	docker exec "$NAME-ntfy" ntfy access notify-tests 'notify-*' rw >/dev/null
	NOTIFY_TEST_NTFY_TOKEN=$(docker exec "$NAME-ntfy" ntfy token add notify-tests 2>&1 | grep -o 'tk_[a-z0-9]*' | head -1)
	[ -n "$NOTIFY_TEST_NTFY_TOKEN" ] || { echo "FAIL: no ntfy token" >&2; docker logs "$NAME-ntfy" >&2; exit 1; }
	NOTIFY_TEST_NTFY=http://ntfy NOTIFY_TEST_SMTP=mailpit:1025 NOTIFY_TEST_MAILPIT=http://mailpit:8025
fi
docker run --rm --name "$NAME-go" --cpus="$CPUS" --network "$NAME" -v "${SRC_MOUNT:-$DIR}:/src" -w /src \
	${CACHE:+-v "$CACHE:/cache" -e GOCACHE=/cache} ${GPATH:+-v "$GPATH:/gopath" -e GOPATH=/gopath} \
	-e CGO_ENABLED=1 -e OWNER="$(id -u):$(id -g)" \
	-e NOTIFY_TEST_NTFY -e NOTIFY_TEST_NTFY_TOKEN -e NOTIFY_TEST_SMTP -e NOTIFY_TEST_MAILPIT \
	-e NOTIFY_TEST_SMTP_USER -e NOTIFY_TEST_SMTP_PASS \
	"$GO" sh -c "apk add -q gcc musl-dev >/dev/null &&
		go vet ./... && test -z \"\$(gofmt -l .)\" && go test -race -count=1 $* ./...; rc=\$?
		chown -R \$OWNER /src ${CACHE:+/cache} ${GPATH:+/gopath}; exit \$rc"
