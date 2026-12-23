// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	defaultModel = "qwen2.5:0.5b"
	localHost    = "127.0.0.1:11435"
	defaultEdge  = "http://host.edge.microstacks.local:11434"
)

type backend struct {
	endpoint    *url.URL
	finished    chan struct{}
	err         error
	stop        func()
	accelerator atomic.Bool
}

type selector struct {
	mode    string
	model   string
	edge    *url.URL
	client  *http.Client
	timeout time.Duration
	local   func(context.Context) (*backend, error)
}

func startOllama(ctx context.Context) (*backend, error) {
	ctx, cancel := context.WithCancel(ctx)
	service := &backend{
		endpoint: &url.URL{Scheme: "http", Host: localHost},
		finished: make(chan struct{}),
	}
	cmd := exec.CommandContext(ctx, "/bin/ollama", "serve")
	cmd.Env = append(os.Environ(), "OLLAMA_HOST="+localHost, "OLLAMA_NO_CLOUD=1")
	cmd.Stdout = os.Stdout
	cmd.Stderr = io.MultiWriter(os.Stderr, &acceleratorLog{found: &service.accelerator})
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	service.stop = func() {
		cancel()
		<-service.finished
	}
	go func() {
		service.err = cmd.Wait()
		close(service.finished)
	}()
	return service, nil
}

func (s selector) choose(ctx context.Context) (*backend, error) {
	var localErr error
	if s.mode != "edge" {
		local, err := s.local(ctx)
		if err == nil {
			probe, cancel := context.WithTimeout(ctx, s.timeout)
			err = ready(probe, s.client, local, s.model)
			if err == nil && s.mode == "auto" {
				err = checkAcceleration(probe, s.client, local, s.model)
			}
			cancel()
			if err == nil {
				log.Printf("Ollama backend: local (model %s)", s.model)
				return local, nil
			}
			local.stop()
		}
		localErr = fmt.Errorf("local Ollama: %w", err)
		if s.mode == "local" {
			return nil, localErr
		}
		log.Printf("%v; trying the edge backend", localErr)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	edge := &backend{endpoint: s.edge, stop: func() {}}
	probe, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	if err := ready(probe, s.client, edge, s.model); err != nil {
		return nil, errors.Join(localErr, fmt.Errorf("edge Ollama at %s is not ready for %s: %w", s.edge, s.model, err))
	}
	log.Printf("Ollama backend: edge %s (model %s)", s.edge, s.model)
	return edge, nil
}

func ready(ctx context.Context, client *http.Client, service *backend, model string) error {
	for {
		probe, cancel := context.WithTimeout(ctx, 2*time.Second)
		var response struct{ Version string }
		err := call(probe, client, service.endpoint, "/api/version", nil, &response)
		cancel()
		if err == nil && response.Version != "" {
			break
		}
		if err == nil {
			err = errors.New("missing Ollama version")
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("could not reach the Ollama API: %w", err)
		case <-service.finished:
			return fmt.Errorf("Ollama exited during startup: %v", service.err)
		case <-time.After(time.Second):
		}
	}

	// An empty prompt loads the model without sending user input or downloading it.
	payload, err := json.Marshal(struct {
		Model  string `json:"model"`
		Prompt string `json:"prompt"`
		Stream bool   `json:"stream"`
	}{Model: model})
	if err != nil {
		return err
	}
	var result struct{ Done bool }
	if err := call(ctx, client, service.endpoint, "/api/generate", payload, &result); err != nil {
		return fmt.Errorf("load model %s: %w", model, err)
	}
	if !result.Done {
		return fmt.Errorf("model %s did not finish loading", model)
	}
	return nil
}

func checkAcceleration(ctx context.Context, client *http.Client, local *backend, model string) error {
	// Ollama can include CPU-backed AMX buffers in size_vram.
	if !local.accelerator.Load() {
		return errors.New("Ollama did not detect a non-CPU accelerator")
	}
	var status struct {
		Models []struct {
			Name     string `json:"name"`
			Model    string `json:"model"`
			SizeVRAM uint64 `json:"size_vram"`
		} `json:"models"`
	}
	if err := call(ctx, client, local.endpoint, "/api/ps", nil, &status); err != nil {
		return fmt.Errorf("check accelerator use: %w", err)
	}
	for _, loaded := range status.Models {
		if (loaded.Name == model || loaded.Model == model) && loaded.SizeVRAM > 0 {
			return nil
		}
	}
	return fmt.Errorf("Ollama did not report accelerator memory for %s", model)
}

func call(ctx context.Context, client *http.Client, endpoint *url.URL, path string, payload []byte, result any) error {
	address := *endpoint
	address.Path = path
	method := http.MethodGet
	if payload != nil {
		method = http.MethodPost
	}
	request, err := http.NewRequestWithContext(ctx, method, address.String(), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %s", path, response.Status)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(result)
}
