# syntax=docker/dockerfile:1
# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS backend
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY ollama/go.mod ollama/*.go ./
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o /ollama-backend .

# Ollama's manifest and blobs are architecture-independent.
FROM scratch AS qwen
ADD --chmod=0644 --checksum=sha256:a8b0c51577010a279d933d14c2a8ab4b268079d44c5c8830c0a93900f1827c67 https://registry.ollama.ai/v2/library/qwen2.5/manifests/0.5b /models/manifests/registry.ollama.ai/library/qwen2.5/0.5b
ADD --chmod=0644 --checksum=sha256:005f95c7475154a17e84b85cd497949d6dd2a4f9d77c096e3c66e4d9c32acaf5 https://registry.ollama.ai/v2/library/qwen2.5/blobs/sha256:005f95c7475154a17e84b85cd497949d6dd2a4f9d77c096e3c66e4d9c32acaf5 /models/blobs/sha256-005f95c7475154a17e84b85cd497949d6dd2a4f9d77c096e3c66e4d9c32acaf5
ADD --chmod=0644 --checksum=sha256:c5396e06af294bd101b30dce59131a76d2b773e76950acc870eda801d3ab0515 https://registry.ollama.ai/v2/library/qwen2.5/blobs/sha256:c5396e06af294bd101b30dce59131a76d2b773e76950acc870eda801d3ab0515 /models/blobs/sha256-c5396e06af294bd101b30dce59131a76d2b773e76950acc870eda801d3ab0515
ADD --chmod=0644 --checksum=sha256:66b9ea09bd5b7099cbb4fc820f31b575c0366fa439b08245566692c6784e281e https://registry.ollama.ai/v2/library/qwen2.5/blobs/sha256:66b9ea09bd5b7099cbb4fc820f31b575c0366fa439b08245566692c6784e281e /models/blobs/sha256-66b9ea09bd5b7099cbb4fc820f31b575c0366fa439b08245566692c6784e281e
ADD --chmod=0644 --checksum=sha256:eb4402837c7829a690fa845de4d7f3fd842c2adee476d5341da8a46ea9255175 https://registry.ollama.ai/v2/library/qwen2.5/blobs/sha256:eb4402837c7829a690fa845de4d7f3fd842c2adee476d5341da8a46ea9255175 /models/blobs/sha256-eb4402837c7829a690fa845de4d7f3fd842c2adee476d5341da8a46ea9255175
ADD --chmod=0644 --checksum=sha256:832dd9e00a68dd83b3c3fb9f5588dad7dcf337a0db50f7d9483f310cd292e92e https://registry.ollama.ai/v2/library/qwen2.5/blobs/sha256:832dd9e00a68dd83b3c3fb9f5588dad7dcf337a0db50f7d9483f310cd292e92e /models/blobs/sha256-832dd9e00a68dd83b3c3fb9f5588dad7dcf337a0db50f7d9483f310cd292e92e

FROM ollama/ollama:0.32.5@sha256:4dea9fb511947e24a84237bb636b0203abcb2ff0d3fbc7b4ff865deb91362131
LABEL org.opencontainers.image.source="https://github.com/microstacks/chatbot"
ENV OLLAMA_MODELS=/opt/ollama/models
# The node grants devices; do not inherit the base image's request for all GPUs.
ENV NVIDIA_VISIBLE_DEVICES=""
COPY --link --from=qwen /models/ /opt/ollama/models/
COPY --link --from=qwen /models/blobs/sha256-832dd9e00a68dd83b3c3fb9f5588dad7dcf337a0db50f7d9483f310cd292e92e /usr/share/licenses/qwen2.5-0.5b/LICENSE
COPY --from=backend /ollama-backend /usr/local/bin/ollama-backend
EXPOSE 11434/tcp
ENTRYPOINT ["/usr/local/bin/ollama-backend"]
CMD []
