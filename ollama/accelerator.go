// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package main

import (
	"bytes"
	"regexp"
	"strings"
	"sync/atomic"
)

// Ollama 0.32.5 emits one structured startup record per detected device.
var inferenceDevice = regexp.MustCompile(`^time=\S+ level=INFO (?:source=\S+ )?msg="inference compute" id=(?:"(?:[^"\\]|\\.)*"|[^" ]+) library=([[:alnum:]_-]+)(?: |$)`)

type acceleratorLog struct {
	found   *atomic.Bool
	line    []byte
	discard bool
}

func (w *acceleratorLog) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 && !w.found.Load() {
		line, rest, complete := bytes.Cut(p, []byte{'\n'})
		if len(w.line)+len(line) > 4096 {
			w.discard = true
		}
		if !w.discard {
			w.line = append(w.line, line...)
		}
		if !complete {
			break
		}
		if !w.discard {
			match := inferenceDevice.FindSubmatch(w.line)
			if len(match) != 0 {
				switch strings.ToLower(string(match[1])) {
				case "cpu", "amx", "blas", "unknown":
				default:
					w.found.Store(true)
				}
			}
		}
		w.line = w.line[:0]
		w.discard = false
		p = rest
	}
	return n, nil
}
