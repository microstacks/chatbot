<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Open WebUI and Ollama

Open WebUI connects to Ollama at `127.0.0.1:11434`. A one-shot vector pulls `qwen2.5:0.5b`.

This repository is a [Microstacks Block Stack](https://github.com/microstacks/stack).
Use a [Shell](https://github.com/microstacks/shell) build with GitHub deployment
support; the published alpha.1 binary does not include it.

## Deploy

```sh
stack deploy --stage github.com/microstacks/open-webui
stack snap -r open-webui.microstacks.local
stack ps -r open-webui.microstacks.local
```

Visit [open-webui.microstacks.local](http://open-webui.microstacks.local/). The first run downloads a model in addition to the container images. Wait for the pull to finish before selecting the model.

## Clean Up

```sh
stack kill -r open-webui.microstacks.local
```
