<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# AI Chatbot (OpenWebUI + Ollama)

Requires [Microstacks 0.2.0-alpha](https://github.com/microstacks/shell/releases/tag/v0.2.0-alpha) or later.

## Recommended Setup

For a single-user trial, use a Linux host with Docker Swarm, 4 CPU cores,
8 GB of RAM, and 20 GB of free disk space. The default
[`qwen2.5:0.5b`](https://ollama.com/library/qwen2.5:0.5b) model is included in
the Ollama image for AMD64 and ARM64. Running locally does not require a
model download.

## Structure

Router: Caddy.

```text
/                      Open WebUI (component)
`-- ollama             Ollama with Qwen (service)
```

## Deploy

```sh
stack deploy github.com/microstacks/chatbot
```

Open [Open WebUI](http://chatbot.microstacks.local/) and select
`qwen2.5:0.5b` to send a message. On Linux, append `0.0.0.0` to the deploy
command to listen on all IPv4 interfaces; open the host's IP in the browser.

## Where Ollama Runs

Open WebUI always uses `http://127.0.0.1:11434`. The Ollama block first checks
whether Ollama detects a non-CPU accelerator and loads the model into its
memory. Otherwise, it uses the edge backend at
`http://host.edge.microstacks.local:11434`.
The block starts listening only after its chosen backend loads the model.

Configure accelerator access on the node and place the same Ollama block on
that node. The block and image do not request GPU IDs or automatically grant
access to all GPUs. The node's runtime must actually inject the chosen device
and any libraries it requires; registering a runtime or reserving a resource
in Swarm is not enough. Ollama must also support the backend for that device.

On Windows, use a Sandbox with the `host.edge.microstacks.local` DNS record.
Start Ollama manually on Windows, configure it to listen on the WSL-facing
gateway address, and load `qwen2.5:0.5b` with `ollama pull`. Set
`OLLAMA_NO_CLOUD=1` on the host for local-only inference and allow the Ollama
port from WSL only. The installer does not set this up yet.

Set these options in `ollama/.block` for a custom deployment:

- `MICROSTACKS_OLLAMA_MODE`: `auto` (default), `edge` to skip the local probe,
  or `local` to run in the container even when only CPU inference is available.
- `MICROSTACKS_OLLAMA_EDGE_URL`: an HTTP(S) origin for a different edge host.
- `MICROSTACKS_OLLAMA_MODEL`: the model the chosen backend must have installed.

## Build the Ollama Image

The [Dockerfile](Dockerfile) verifies the Qwen manifest and each model blob,
including its upstream license, before placing them in Ollama's model store.
Build for the current architecture and test generation with networking disabled:

```sh
docker build -t microstacks/ollama-qwen:edge-v1 .
sh tests/offline.sh microstacks/ollama-qwen:edge-v1
sh tests/edge.sh microstacks/ollama-qwen:edge-v1
```
