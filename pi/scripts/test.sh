#!/bin/sh
# The plugin's type check and tests in a throwaway container of the image's Node. The tests
# run the real pi against a fake endpoint (test/mock-llm.ts) and a fake of
# gosidian's MCP (test/mock-mcp.ts), and need git for the repositories:
# the container installs it as root, then gives node_modules back to the
# caller's user.
#
#   pi/scripts/test.sh
set -eu
DIR=$(cd "$(dirname "$0")/.." && pwd)
# The Node of the plugin's image, so the tests run on what it ships.
NODE=$(awk '$1 == "FROM" { for (i = 2; i <= NF; i++) if ($i ~ /^node:/) { print $i; exit } }' "$DIR/Dockerfile")
docker run --rm -e npm_config_update_notifier=false -e OWNER="$(id -u):$(id -g)" \
	-v "$DIR":/app -v "$DIR/../agent-kit":/agent-kit -w /app "$NODE" \
	sh -c 'apk add --no-cache git >/dev/null && npm ci --ignore-scripts --no-audit --no-fund --loglevel=error && npm run check && npm test; s=$?; chown -R "$OWNER" /app/node_modules; exit $s'
