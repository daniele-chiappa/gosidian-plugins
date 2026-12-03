#!/bin/sh
# The plugin's type check and tests in a throwaway container of the image's Node. The
# tests of the repositories need git, which the image lacks: the container
# runs as root to add it, and gives back to the caller's user every file it
# made (nothing in the repository stays root's). The tests need neither
# Claude Code nor the API: a fake of each (test/fake-claude.ts,
# test/mock-api.ts) stands in.
#
#   claude/scripts/test.sh
set -eu
DIR=$(cd "$(dirname "$0")/.." && pwd)
# The Node of the plugin's image, so the tests run on what it ships.
NODE=$(awk '$1 == "FROM" { for (i = 2; i <= NF; i++) if ($i ~ /^node:/) { print $i; exit } }' "$DIR/Dockerfile")
docker run --rm -e HOME=/tmp -e npm_config_update_notifier=false -e OWNER="$(id -u):$(id -g)" \
	-v "$DIR":/app -v "$DIR/../agent-kit":/agent-kit -w /app "$NODE" \
	sh -c 'rc=0
		{ apk add --no-cache git >/dev/null && npm ci --ignore-scripts --no-audit --no-fund --loglevel=error && npm run check && npm test; } || rc=$?
		find /app /agent-kit -xdev -user 0 -exec chown -h "$OWNER" {} +
		exit $rc'
