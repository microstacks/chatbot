<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# AI Chatbot (OpenWebUI + Ollama)

Requires [Microstacks 0.2.0-alpha](https://github.com/microstacks/shell/releases/tag/v0.2.0-alpha) or later.

## Recommended Setup

For a single-user trial, use a Linux host with Docker Swarm, 4 CPU cores,
8 GB of RAM, and 20 GB of free disk space. The default
[`qwen2.5:0.5b`](https://ollama.com/library/qwen2.5:0.5b) model runs on the CPU;
no GPU is required. Qwen is included in the Ollama image for AMD64 and
ARM64. The first deployment downloads the container images, but Ollama
does not need to download the model at startup.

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

## Build the Ollama Image

The [Dockerfile](Dockerfile) verifies the Qwen manifest and each model blob,
including its upstream license, before placing them in Ollama's model store.
Build for the current architecture and test generation with networking disabled:

```sh
docker build -t ollama-qwen:test .
sh tests/offline.sh ollama-qwen:test
```
