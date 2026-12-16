#!/usr/bin/env bash
# Runs the tests and a smoke test of redish against Redis 7 and 8 in
# containers (docker or podman). Usage: ./test-redis-connectivity.sh [7 8 ...]
# Uses host port 16379 so that a local Redis on 6379 is not disturbed.
set -euo pipefail

PORT="${REDISH_TEST_PORT:-16379}"
PASSWORD="testpassword123" # throwaway, the container only lives for this script
NAME="redish-test-redis-$$"

if command -v docker >/dev/null 2>&1; then
    ENGINE=docker
elif command -v podman >/dev/null 2>&1; then
    ENGINE=podman
else
    echo "Neither docker nor podman found. Install one to run these tests." >&2
    exit 1
fi

cleanup() {
    "$ENGINE" rm -f "$NAME" >/dev/null 2>&1 || true
}
trap cleanup EXIT

versions=("$@")
if [[ ${#versions[@]} -eq 0 ]]; then
    versions=(7 8)
fi

for version in "${versions[@]}"; do
    echo "=== Redis ${version}"
    cleanup
    "$ENGINE" run -d --name "$NAME" -p "127.0.0.1:${PORT}:6379" "redis:${version}-alpine" \
        redis-server --requirepass "$PASSWORD" >/dev/null

    for _ in $(seq 1 30); do
        if [[ "$("$ENGINE" exec --env REDISCLI_AUTH="$PASSWORD" "$NAME" redis-cli ping 2>/dev/null)" == PONG ]]; then
            break
        fi
        sleep 1
    done
    [[ "$("$ENGINE" exec --env REDISCLI_AUTH="$PASSWORD" "$NAME" redis-cli ping)" == PONG ]]

    export REDIS_PASSWORD="$PASSWORD"
    CI=1 REDIS_URL="localhost:${PORT}" go test -race -count=1 ./...
    timeout 10s go run . -uri "localhost:${PORT}" -commands 'PING;SET test:script "it works";GET test:script;DEL test:script'
    echo "Redis ${version} passed"
done
