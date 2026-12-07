#!/bin/sh
# Tests the image as it runs in production: its user (notify, 1000), no
# capabilities, no new privileges, a read-only root, /tmp in tmpfs, the
# state in a volume, the credentials as files mounted read-only, on a
# network with no way out (--internal), beside a real ntfy (deny-all, a
# token, no attachments) and a real Mailpit (a user and a password). The
# harness (scripts/separation, Go, run with go run) fakes Telegram's Bot
# API and gosidian (its resume address, its file tickets), keeps a host
# outside the preset that counts what reaches it, and drives send, ask and
# cancel through MCP, with images by reference; it fails if a destination
# not in the preset is taken, if the plugin calls another host (an image's
# url among them), if a GET or a press of someone not allowed decides, or
# if a secret is in an output. Then, here: no secret, no token of the reply
# page and no file ticket in the plugin's log or its state (the resume key
# only where the answer goes), the state the user's and mode 600, only the
# server running, no capability, the root read-only.
#
#   notify/scripts/separation-test.sh                 build gosidian-notify:test, then test it
#   IMAGE=gosidian-notify:0.3.0 notify/scripts/separation-test.sh
set -eu
DIR=$(cd "$(dirname "$0")/.." && pwd)
# The Go of the stage that builds the binary, for the harness.
GO=$(awk '$1 == "FROM" { for (i = 2; i <= NF; i++) if ($i ~ /^golang:/) { print $i; exit } }' "$DIR/Dockerfile")
IMAGE=${IMAGE:-}
NTFY_IMAGE=binwiederhier/ntfy:v2.28.0
MAILPIT_IMAGE=axllent/mailpit:v1.31.4
NAME=notify-separation-$$
TMP=$(mktemp -d)
cleanup() {
	docker rm -fv "$NAME-plugin" "$NAME-harness" "$NAME-ntfy" "$NAME-mailpit" "$NAME-modules" >/dev/null 2>&1 || true
	docker network rm "$NAME" >/dev/null 2>&1 || true
	docker volume rm "$NAME-state" "$NAME-go" >/dev/null 2>&1 || true
	rm -rf "$TMP"
}
trap cleanup EXIT
if [ -z "$IMAGE" ]; then
	IMAGE=gosidian-notify:test
	docker build -q -t "$IMAGE" "$DIR" >/dev/null
fi
docker network create --internal "$NAME" >/dev/null
docker volume create "$NAME-state" >/dev/null
# The harness's modules and its build, made while the network is still
# reachable; on the test's network it has no way out either.
docker volume create "$NAME-go" >/dev/null
docker run --rm --name "$NAME-modules" -v "$NAME-go":/go-cache -e GOPATH=/go-cache/path -e GOCACHE=/go-cache/build \
	-v "$DIR":/src:ro -w /src "$GO" sh -c 'go build -o /dev/null ./scripts/separation && chmod -R a+rwX /go-cache'

# The credentials: values a leak would show, in files the plugin's user
# reads. They reach the containers through the environment, never a
# command line: docker takes the value of a bare -e NAME from its own.
SEP_BOT="987654321:SEP-bot-secret-$(head -c 12 /dev/urandom | od -An -tx1 | tr -d ' \n')"
SEP_SMTP_PASS="sep-smtp-$(head -c 12 /dev/urandom | od -An -tx1 | tr -d ' \n')"
SEP_KEY=$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')
NTFY_PASSWORD=$(head -c 12 /dev/urandom | od -An -tx1 | tr -d ' \n')
MP_SMTP_AUTH="notify:$SEP_SMTP_PASS"
export SEP_BOT SEP_SMTP_PASS SEP_KEY NTFY_PASSWORD MP_SMTP_AUTH
mkdir -p "$TMP/secrets" "$TMP/out"
chmod 755 "$TMP/secrets"
chmod 777 "$TMP/out"

docker run -d --name "$NAME-ntfy" --network "$NAME" --network-alias ntfy \
	-e NTFY_BASE_URL=http://ntfy -e NTFY_LISTEN_HTTP=:80 -e NTFY_AUTH_FILE=/tmp/auth.db -e NTFY_AUTH_DEFAULT_ACCESS=deny-all \
	"$NTFY_IMAGE" serve >/dev/null
docker run -d --name "$NAME-mailpit" --network "$NAME" --network-alias mailpit \
	-e MP_SMTP_AUTH -e MP_SMTP_AUTH_ALLOW_INSECURE=true "$MAILPIT_IMAGE" >/dev/null
for i in $(seq 1 60); do
	docker exec "$NAME-ntfy" ntfy user list >/dev/null 2>&1 && break
	sleep 1
done
docker exec -e NTFY_PASSWORD "$NAME-ntfy" ntfy user add notify-plugin >/dev/null
docker exec "$NAME-ntfy" ntfy access notify-plugin 'notify-*' rw >/dev/null
SEP_NTFY_TOKEN=$(docker exec "$NAME-ntfy" ntfy token add notify-plugin 2>&1 | grep -o 'tk_[a-z0-9]*' | head -1)
export SEP_NTFY_TOKEN
[ -n "$SEP_NTFY_TOKEN" ] || { echo "FAIL: no ntfy token" >&2; exit 1; }
printf '%s\n' "$SEP_BOT" >"$TMP/secrets/telegram-bot-token"
printf '%s\n' "$SEP_NTFY_TOKEN" >"$TMP/secrets/ntfy-token"
printf 'notify\n' >"$TMP/secrets/smtp-user"
printf '%s\n' "$SEP_SMTP_PASS" >"$TMP/secrets/smtp-password"
chmod 444 "$TMP/secrets"/*
cat >"$TMP/preset.yaml" <<YAML
name: notify
public_url: http://notify:8080
gosidian_url: http://harness:8082
time_zone: Europe/Rome
channels:
  telegram: {token_file: /run/secrets/telegram-bot-token, api_url: "http://harness:8081", poll_timeout: 2}
  ntfy: {server: "http://ntfy", token_file: /run/secrets/ntfy-token}
  email: {host: mailpit, port: 1025, security: none, user_file: /run/secrets/smtp-user, password_file: /run/secrets/smtp-password, from: "Notify <notify@example.com>"}
people:
  alice: {telegram: 111111111, ntfy: notify-sep-alice, email: alice@example.com}
  bob: {telegram: 222222222, ntfy: notify-sep-bob, email: bob@example.com}
  carol: {telegram: 333333333}
rooms:
  team:
    telegram: {chat: -1001234567890, topics: {agents: 15}}
    ntfy: notify-sep-team
YAML
chmod 644 "$TMP/preset.yaml"

docker run -d --name "$NAME-harness" --network "$NAME" --network-alias harness \
	-u "$(id -u):$(id -g)" -e HOME=/tmp -e SEP_BOT -e SEP_NTFY_TOKEN -e SEP_SMTP_PASS -e SEP_KEY \
	-v "$NAME-go":/go-cache -e GOPATH=/go-cache/path -e GOCACHE=/go-cache/build -e GOPROXY=off -e GOFLAGS=-mod=readonly \
	-v "$DIR":/src:ro -v "$TMP/out":/out -w /src "$GO" go run ./scripts/separation >/dev/null
docker run -d --name "$NAME-plugin" --network "$NAME" --network-alias notify \
	--cap-drop ALL --security-opt no-new-privileges:true --read-only --tmpfs /tmp:mode=1777 --pids-limit 256 \
	-e GOSIDIAN_PLUGIN_TOKEN=t0k-separation \
	-v "$NAME-state":/var/lib/gosidian-notify -v "$TMP/secrets":/run/secrets:ro -v "$TMP/preset.yaml":/etc/gosidian-notify/preset.yaml:ro \
	"$IMAGE" >/dev/null

rc=$(docker wait "$NAME-harness")
docker logs "$NAME-harness"
fail=0
[ "$rc" = 0 ] || fail=1

c="$NAME-plugin"
logs=$(docker logs "$c" 2>&1)
state=$(docker exec "$c" cat /var/lib/gosidian-notify/state.json)
leaks=""
for s in "$SEP_BOT" "${SEP_BOT#*:}" "$SEP_NTFY_TOKEN" "$SEP_SMTP_PASS" "$SEP_KEY" $(cat "$TMP/out/tokens" 2>/dev/null); do
	printf '%s' "$logs" | grep -qF -- "$s" && leaks="$leaks log:${s%"${s#????}"}…"
	[ "$s" = "$SEP_KEY" ] && continue
	printf '%s' "$state" | grep -qF -- "$s" && leaks="$leaks state:${s%"${s#????}"}…"
done
# The resume key is kept only where the answer goes: each question's
# resume.
printf '%s' "$state" | sed 's/"resume":"[^"]*"//g' | grep -qF -- "$SEP_KEY" && leaks="$leaks state:the-resume-key-outside-resume"
if [ -n "$leaks" ]; then
	echo "FAIL: secrets in the log or the state:$leaks" >&2
	fail=1
else
	echo "ok: no credential, resume key, reply-page token or file ticket in the plugin's log ($(printf '%s\n' "$logs" | wc -l) lines) or its state (the key only where the answer goes)"
fi
[ "$(printf '%s' "$state" | grep -c '"tokens":{"[0-9a-f]\{64\}"')" -ge 1 ] && echo "ok: the reply page's tokens kept as SHA-256 hashes" || { echo "FAIL: no hashed token in the state" >&2; fail=1; }
perm=$(docker exec "$c" stat -c '%u %a' /var/lib/gosidian-notify/state.json)
[ "$perm" = "1000 600" ] && echo "ok: the state is the user's, mode 600" || { echo "FAIL: the state is $perm" >&2; fail=1; }
# The processes: the server (1), nothing below it. docker exec's own
# processes have no parent in the container (0).
procs=$(docker exec "$c" ps -o pid=,ppid=,user=,args=)
server=$(echo "$procs" | awk '$1 == 1 {print $4}')
others=$(echo "$procs" | awk '$1 != 1 && $2 != 0 {print}')
if [ "$server" != /usr/local/bin/gosidian-notify ] || [ -n "$others" ]; then
	echo "FAIL: processes besides the server:" >&2
	echo "$procs" >&2
	fail=1
else
	echo "ok: only the server runs: $(echo "$procs" | awk '$1 == 1 {$2 = ""; print}')"
fi
uid=$(docker exec "$c" sh -c 'id -u')
[ "$uid" = 1000 ] || { echo "FAIL: the server's user is $uid" >&2; fail=1; }
root=$(docker exec "$c" awk '$2 == "/" { split($4, o, ","); print o[1] }' /proc/mounts)
[ "$root" = ro ] || { echo "FAIL: the root is mounted $root" >&2; fail=1; }
docker exec "$c" sh -c 'touch /x 2>/dev/null' && { echo "FAIL: the root is writable" >&2; fail=1; }
caps=$(docker exec "$c" sh -c 'grep -E "^Cap(Eff|Prm)" /proc/1/status' | awk '{print $2}' | sort -u | tr '\n' ' ')
[ "$caps" = "0000000000000000 " ] || { echo "FAIL: capabilities $caps" >&2; fail=1; }
[ "$fail" = 0 ] || { echo "--- the plugin's log:" >&2; echo "$logs" >&2; exit 1; }
echo "ok: the image as in production: user 1000, no capabilities, a read-only root, no way out of its network, no secret in its outputs, log or state"
