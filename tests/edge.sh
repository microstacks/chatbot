#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

set -eu
image=${1:?usage: sh tests/edge.sh IMAGE [PLATFORM]}
platform=${2:-$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}')}
network=$(docker network create --internal "ollama-edge-test-$$")
edge=
client=

cleanup() {
	status=$?
	trap - EXIT
	for task in "$client" "$edge"; do
		[ -n "$task" ] || continue
		if [ "$status" -ne 0 ]; then
			docker logs --tail 100 "$task" >&2 || true
		fi
		docker rm -f "$task" >/dev/null || true
	done
	docker network rm "$network" >/dev/null || true
	exit "$status"
}
trap cleanup EXIT

edge=$(docker run -d --pull=never --platform "$platform" --network "$network" \
	--network-alias host.edge.microstacks.local --entrypoint /bin/ollama \
	-e OLLAMA_HOST=0.0.0.0:11434 -e OLLAMA_NO_CLOUD=1 "$image" serve)
# The default Docker runtime does not pass accelerator devices to this test.
client=$(docker run -d --pull=never --platform "$platform" --network "$network" --runtime runc \
	-e OLLAMA_HOST=127.0.0.1:11434 "$image")

attempt=0
until docker exec "$client" ollama list 2>/dev/null |
	awk '$1 == "qwen2.5:0.5b" { found=1 } END { exit !found }'; do
	attempt=$((attempt + 1))
	if [ "$attempt" -ge 120 ]; then
		printf 'Ollama edge did not become ready within 120 seconds\n' >&2
		exit 1
	fi
	sleep 1
done
logs=$(docker logs "$client" 2>&1)
printf '%s\n' "$logs" | grep -Fq 'Ollama did not detect a non-CPU accelerator'
printf '%s\n' "$logs" | grep -Fq 'Ollama backend: edge http://host.edge.microstacks.local:11434'
reply=$(docker exec "$client" timeout 120 ollama run \
	qwen2.5:0.5b 'Reply with one word: ready.' 2>/dev/null)
test -n "$reply"
printf 'Qwen generated through the Ollama edge on %s: %s\n' "$platform" "$reply"
