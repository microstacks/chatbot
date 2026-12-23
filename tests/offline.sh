#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

set -eu
image=${1:?usage: sh tests/offline.sh IMAGE [PLATFORM]}
platform=${2:-$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}')}
container=$(docker run -d --pull=never --platform "$platform" --network none \
	-e BIND_ADDRESS=127.0.0.1 -e OLLAMA_HOST=127.0.0.1:11434 \
	-e MICROSTACKS_OLLAMA_MODE=local "$image")

cleanup() {
	status=$?
	trap - EXIT
	if [ "$status" -ne 0 ]; then
		docker logs --tail 100 "$container" >&2 || true
	fi
	docker rm -f "$container" >/dev/null
	exit "$status"
}
trap cleanup EXIT

attempt=0
until docker exec "$container" ollama list >/dev/null 2>&1; do
	attempt=$((attempt + 1))
	if [ "$attempt" -ge 120 ]; then
		printf 'Ollama did not start within 120 seconds\n' >&2
		exit 1
	fi
	sleep 1
done
docker exec "$container" ollama list |
	awk '$1 == "qwen2.5:0.5b" { found=1 } END { exit !found }'
reply=$(docker exec "$container" timeout 120 ollama run \
	qwen2.5:0.5b 'Reply with one word: ready.' 2>/dev/null)
test -n "$reply"
printf 'Qwen generated a response without networking on %s: %s\n' "$platform" "$reply"
