#!/usr/bin/env bash
set -euo pipefail

repo_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp_dir="$(mktemp -d)"
port="${MOCK_API_TEST_PORT:-18081}"
addr="127.0.0.1:${port}"
server_pid=""

cleanup() {
	if [[ -n "$server_pid" ]]; then
		kill "$server_pid" 2>/dev/null || true
		wait "$server_pid" 2>/dev/null || true
	fi
	rm -rf "$tmp_dir"
}
trap cleanup EXIT

cd "$repo_dir"
go build -o "$tmp_dir/mockapi" ./cmd/mockapi
MOCK_API_ADDR="$addr" "$tmp_dir/mockapi" >"$tmp_dir/server.log" 2>&1 &
server_pid=$!

ready=0
for _ in $(seq 1 50); do
	if curl --silent --fail "http://${addr}/healthz" >/dev/null; then
		ready=1
		break
	fi
	sleep 0.1
done

if [[ "$ready" != "1" ]]; then
	cat "$tmp_dir/server.log" >&2
	echo "Mock API did not become ready at ${addr}" >&2
	exit 1
fi

export MOCK_API_TEST_URL="http://${addr}/api"
seq 1 250 | xargs -P 250 -I '{}' sh -c \
	'curl --silent --output /dev/null --write-out "%{http_code}\n" "$MOCK_API_TEST_URL"' \
	> "$tmp_dir/statuses"

successes="$(awk '$1 == 200 { count++ } END { print count+0 }' "$tmp_dir/statuses")"
limited="$(awk '$1 == 429 { count++ } END { print count+0 }' "$tmp_dir/statuses")"
other="$(awk '$1 != 200 && $1 != 429 { count++ } END { print count+0 }' "$tmp_dir/statuses")"

printf 'HTTP 200: %s\nHTTP 429: %s\nOther:    %s\n' "$successes" "$limited" "$other"

if [[ "$successes" -ne 200 || "$limited" -lt 1 || "$other" -ne 0 ]]; then
	echo "Expected the burst to admit 200 requests and rate-limit the rest." >&2
	exit 1
fi
