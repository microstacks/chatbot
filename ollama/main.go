// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	mode := setting("MICROSTACKS_OLLAMA_MODE", "auto")
	if mode != "auto" && mode != "edge" && mode != "local" {
		return fmt.Errorf("MICROSTACKS_OLLAMA_MODE must be auto, local, or edge")
	}
	var edge *url.URL
	if mode != "local" {
		var err error
		edge, err = edgeURL(setting("MICROSTACKS_OLLAMA_EDGE_URL", defaultEdge))
		if err != nil {
			return err
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	selected, err := (selector{
		mode: mode, model: setting("MICROSTACKS_OLLAMA_MODEL", defaultModel), edge: edge,
		client: client, timeout: 90 * time.Second, local: startOllama,
	}).choose(ctx)
	if err != nil {
		return err
	}
	defer selected.stop()

	// Bind the declared port to the address assigned by Overlay, not the
	// private loopback port used by the embedded Ollama subprocess.
	address := net.JoinHostPort(setting("BIND_ADDRESS", "0.0.0.0"), "11434")
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer listener.Close()
	server := &http.Server{
		Handler:           proxy(selected.endpoint, transport),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errs := make(chan error, 1)
	go func() { errs <- server.Serve(listener) }()
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		defer server.Close()
		return server.Shutdown(shutdown)
	case <-selected.finished:
		_ = server.Close()
		if err := ctx.Err(); err != nil {
			return err
		}
		return fmt.Errorf("local Ollama stopped: %v", selected.err)
	case err := <-errs:
		return err
	}
}

func proxy(endpoint *url.URL, transport http.RoundTripper) http.Handler {
	return &httputil.ReverseProxy{
		Rewrite:       func(request *httputil.ProxyRequest) { request.SetURL(endpoint) },
		Transport:     transport,
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			log.Printf("Ollama request failed: %v", err)
			http.Error(w, "Ollama backend unavailable", http.StatusBadGateway)
		},
	}
}

func edgeURL(value string) (*url.URL, error) {
	address, err := url.Parse(value)
	if err != nil || (address.Scheme != "http" && address.Scheme != "https") || address.Hostname() == "" ||
		address.User != nil || (address.Path != "" && address.Path != "/") || address.RawQuery != "" ||
		address.ForceQuery || address.Fragment != "" {
		return nil, fmt.Errorf("MICROSTACKS_OLLAMA_EDGE_URL must be an HTTP(S) origin without credentials")
	}
	address.Path = ""
	return address, nil
}

func setting(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
