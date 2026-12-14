#!/bin/bash
# Stops the server ci/dev-server.sh started and waits until it has gone: the next one then finds its ports free, and a server built for coverage
# has written what it ran (redix-api #141). Nothing to stop is no error.
set -euo pipefail
pid_file="$RUNNER_TEMP/redix-server.pid"
[ -f "$pid_file" ] || exit 0
pid="$(cat "$pid_file")"
kill "$pid" 2> /dev/null || true
while kill -0 "$pid" 2> /dev/null; do sleep 1; done
rm -f "$pid_file"
