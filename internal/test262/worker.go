// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tom96da/esgo/internal/feature"
)

// workerConfig is what the driver sends a worker process before its first request.
type workerConfig struct {
	Root        string   `json:"root"`
	Features    []string `json:"features,omitempty"`
	MemoryLimit uint64   `json:"memoryLimit,omitempty"`
}

// request asks a worker to run a case. The configuration, the requests and the responses are JSON values, one per
// line.
type request struct {
	ID   int    `json:"id"`
	Path string `json:"path"`
	Mode Mode   `json:"mode"`
}

// response is the outcome of a request, with the memory that the worker held after it. When OverLimit is set, it
// reports instead that the worker holds more memory than the memory limit while it runs the request.
type response struct {
	stages

	ID        int    `json:"id"`
	Status    Status `json:"status"`
	Message   string `json:"message,omitempty"`
	Detail    string `json:"detail,omitempty"`
	Memory    uint64 `json:"memory,omitempty"`
	OverLimit bool   `json:"overLimit,omitempty"`
}

const strictDirective = "\"use strict\";\n"

// memoryInterval is how often a worker compares the memory it holds with the memory limit.
const memoryInterval = 100 * time.Millisecond

// worker runs cases one at a time, in a worker process or on a goroutine of the goroutine pool.
type worker struct {
	root     string
	engine   Engine
	features feature.Set
	harness  map[string]string
}

func newWorker(engine Engine, root string, features feature.Set) *worker {
	return &worker{root: root, engine: engine, features: features, harness: map[string]string{}}
}

// ServeWorker runs the cases that the driver of a process pool sends on in, and writes their outcomes on out. It
// returns when in ends, even while a case runs, so that a worker does not outlive its driver. The process that runs it
// is a worker of that pool, ends when it returns, and writes nothing else on out.
func ServeWorker(engine Engine, in io.Reader, out io.Writer) error {
	dec := json.NewDecoder(in)
	var config workerConfig
	if err := dec.Decode(&config); err != nil {
		return fmt.Errorf("reading the configuration: %w", err)
	}
	features, err := feature.Parse(strings.Join(config.Features, ","))
	if err != nil {
		return fmt.Errorf("the proposals: %w", err)
	}
	responses := &responder{enc: json.NewEncoder(out)}
	if config.MemoryLimit > 0 {
		go responses.watchMemory(config.MemoryLimit)
	}
	const ends = 2 // Of the requests and of the worker, so that the later one does not wait.
	requests, ended := make(chan request), make(chan error, ends)
	go func() { ended <- readRequests(dec, requests) }()
	go func() { ended <- newWorker(engine, config.Root, features).serve(requests, responses) }()
	return <-ended
}

// readRequests passes requests on until they end, which is no error.
func readRequests(dec *json.Decoder, requests chan<- request) error {
	for {
		var req request
		if err := dec.Decode(&req); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("reading a request: %w", err)
		}
		requests <- req
	}
}

func (w *worker) serve(requests <-chan request, responses *responder) error {
	for req := range requests {
		resp := response{ID: req.ID}
		responses.running.Store(int64(req.ID))
		w.run(&req, &resp)
		responses.running.Store(0)
		resp.Memory = heldMemory()
		if err := responses.send(&resp); err != nil {
			return err
		}
	}
	return nil
}

// responder writes the responses of a worker process, from its loop and from the watch of its memory.
type responder struct {
	mu  sync.Mutex
	enc *json.Encoder
	// The ID of the request that the worker runs, or 0 between requests.
	running atomic.Int64
}

func (r *responder) send(resp *response) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.enc.Encode(resp); err != nil {
		return fmt.Errorf("writing a response: %w", err)
	}
	return nil
}

// watchMemory tells the driver when the worker holds more memory than limit while it runs a request, once for each
// request, and the driver then stops it.
func (r *responder) watchMemory(limit uint64) {
	ticker := time.NewTicker(memoryInterval)
	defer ticker.Stop()
	var told int64
	for range ticker.C {
		id := r.running.Load()
		if id == 0 || id == told {
			continue
		}
		if held := heldMemory(); held > limit {
			told = id
			if r.send(&response{ID: int(id), OverLimit: true, Memory: held}) != nil {
				return
			}
		}
	}
}

func (w *worker) run(req *request, resp *response) {
	defer func() {
		if v := recover(); v != nil {
			resp.Status, resp.Message, resp.Detail = Crash, fmt.Sprintf("engine panic: %v", v), string(debug.Stack())
		}
	}()
	began := time.Now()
	t, err := w.load(req)
	resp.Load = time.Since(began)
	if err != nil {
		resp.Status, resp.Message = Fail, err.Error()
		return
	}
	began = time.Now()
	defer func() { resp.Tests = time.Since(began) - resp.Setup }() // A panic of the engine counts too.
	r := w.engine.Run(t)
	resp.Setup = r.Setup
	resp.Status, resp.Message = judge(t, &r)
}

// load reads a test and its harness files.
func (w *worker) load(req *request) (*Test, error) {
	src, err := readTest(w.root, req.Path)
	if err != nil {
		return nil, err
	}
	meta := parseMetadata(src)
	t := &Test{
		Path:     req.Path,
		File:     testFile(w.root, req.Path),
		Mode:     req.Mode,
		Source:   src,
		Metadata: meta,
		Features: w.features,
		CanBlock: !meta.HasFlag(flagCanBlockIsFalse),
	}
	if req.Mode == Strict {
		t.Source = strictDirective + src
	}
	for _, name := range meta.harness() {
		include, err := w.include(name)
		if err != nil {
			return nil, err
		}
		t.Harness = append(t.Harness, include)
	}
	return t, nil
}

func (w *worker) include(name string) (Include, error) {
	if src, ok := w.harness[name]; ok {
		return Include{Name: name, Source: src}, nil
	}
	b, err := os.ReadFile(filepath.Join(w.root, "harness", filepath.FromSlash(name)))
	if err != nil {
		return Include{}, fmt.Errorf("reading the harness: %w", err)
	}
	w.harness[name] = string(b)
	return Include{Name: name, Source: string(b)}, nil
}
