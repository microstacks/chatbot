// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func ollamaAPI(t *testing.T, vram int, installed bool) *url.URL {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/version":
			fmt.Fprint(w, `{"version":"test"}`)
		case "/api/generate":
			var request struct {
				Model  string
				Prompt string
				Stream bool
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil ||
				request.Model != defaultModel || request.Prompt != "" || request.Stream || r.Method != http.MethodPost {
				t.Errorf("invalid model preload: %+v (%v)", request, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if !installed {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			fmt.Fprint(w, `{"done":true}`)
		case "/api/ps":
			fmt.Fprintf(w, `{"models":[{"name":"other:latest","size_vram":1000},{"model":%q,"size_vram":%d}]}`, defaultModel, vram)
		default:
			t.Errorf("unexpected Ollama request: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	endpoint, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return endpoint
}

func TestBackendSelection(t *testing.T) {
	for _, tc := range []struct {
		name      string
		mode      string
		vram      int
		device    bool
		edgeModel bool
		want      string
	}{
		{"accelerated local", "auto", 1024, true, true, "local"},
		{"CPU falls back to edge", "auto", 0, false, true, "edge"},
		{"CPU AMX buffer is not accelerator memory", "auto", 1024, false, true, "edge"},
		{"detected device without offload falls back", "auto", 0, true, true, "edge"},
		{"explicit local allows CPU", "local", 0, false, false, "local"},
		{"explicit edge skips local", "edge", 1024, true, true, "edge"},
		{"edge missing configured model", "auto", 0, false, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			local := ollamaAPI(t, tc.vram, true)
			edge := ollamaAPI(t, 0, tc.edgeModel)
			started, stopped := false, false
			selected, err := (selector{
				mode: tc.mode, model: defaultModel, edge: edge, timeout: 3 * time.Second, client: http.DefaultClient,
				local: func(context.Context) (*backend, error) {
					started = true
					service := &backend{endpoint: local, stop: func() { stopped = true }}
					service.accelerator.Store(tc.device)
					return service, nil
				},
			}).choose(context.Background())
			if started != (tc.mode != "edge") || stopped != (started && tc.want != "local") {
				t.Fatalf("local lifecycle: started=%v stopped=%v", started, stopped)
			}
			if tc.want == "" {
				if err == nil || !strings.Contains(err.Error(), "edge Ollama") ||
					!strings.Contains(err.Error(), "404") || !strings.Contains(err.Error(), defaultModel) {
					t.Fatalf("expected a clear missing model error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer selected.stop()
			want := edge
			if tc.want == "local" {
				want = local
			}
			if selected.endpoint != want {
				t.Fatalf("selected %s, want %s", selected.endpoint, want)
			}
		})
	}
}

func TestDiscoveryLogRequiresANonCPUDevice(t *testing.T) {
	var found atomic.Bool
	w := &acceleratorLog{found: &found}
	for _, chunk := range []string{
		"time=2026-12-23T12:15:21Z level=INFO source=types.go:50 msg=\"inference compute\" id=cpu library=cpu\n",
		"load_tensors:          AMX model buffer size =   225.48 MiB\n",
		"time=2026-12-23T12:15:21Z level=INFO msg=\"irrelevant\" library=CUDA\n",
		strings.Repeat("x", 5000),
		"time=2026-12-23T12:15:21Z level=INFO msg=\"inference compute\" id=GPU0 library=CUDA\n",
	} {
		if n, err := w.Write([]byte(chunk)); n != len(chunk) || err != nil {
			t.Fatalf("unexpected write result: %d, %v", n, err)
		}
	}
	if found.Load() {
		t.Fatal("CPU inference logs were treated as hardware acceleration")
	}
	_, _ = w.Write([]byte("time=2026-12-23T12:15:21Z level=INFO source=types.go:30 msg=\"inference "))
	_, _ = w.Write([]byte("compute\" id=\"GPU 0\" library=Vulkan name=\"GPU 0\"\n"))
	if !found.Load() {
		t.Fatal("did not detect the device across two writes")
	}
}

func TestEdgeProxyStreamsWithoutChangingTheAPI(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.String() != "/api/chat?tag=keep" {
			t.Errorf("unexpected proxied request: %s %s", r.Method, r.URL)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["model"] != defaultModel {
			t.Errorf("unexpected proxied request body: %v (%v)", body, err)
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		fmt.Fprintln(w, `{"message":"hello"}`)
		w.(http.Flusher).Flush()
		select {
		case <-release:
			fmt.Fprintln(w, `{"done":true}`)
		case <-r.Context().Done():
		}
	}))
	defer upstream.Close()
	endpoint, err := edgeURL(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(proxy(endpoint, http.DefaultTransport))
	defer server.Close()
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Post(server.URL+"/api/chat?tag=keep", "application/json",
		strings.NewReader(fmt.Sprintf(`{"model":%q}`, defaultModel)))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	reader := bufio.NewScanner(response.Body)
	if response.StatusCode != http.StatusOK || !reader.Scan() || reader.Text() != `{"message":"hello"}` {
		t.Fatalf("first chunk not flushed: status=%d line=%q error=%v", response.StatusCode, reader.Text(), reader.Err())
	}
	close(release)
	if !reader.Scan() || reader.Text() != `{"done":true}` {
		t.Fatalf("second chunk missing: line=%q error=%v", reader.Text(), reader.Err())
	}
}

func TestEdgeOriginRejectsAmbiguousConfiguration(t *testing.T) {
	for _, input := range []string{
		"file:///tmp/test", "http://user:secret@edge:11434", "http://edge:11434/api",
		"http://edge:11434?redirect=bad", "http://edge:11434#model",
	} {
		if _, err := edgeURL(input); err == nil {
			t.Errorf("accepted invalid edge origin %q", input)
		}
	}
}
