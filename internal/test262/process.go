// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// exitWait is how long a worker that ended its output may take to exit before it is killed.
const exitWait = 2 * time.Second

// processPool runs cases in worker processes, each running one case at a time. A worker that crashes or times out
// is stopped, and one that holds more memory than the worker limit after a case is replaced. The next case starts a new
// worker.
type processPool struct {
	command     []string      // The program and the arguments that start a worker.
	env         []string      // Added to the environment of a worker.
	config      *workerConfig // What each worker receives first.
	workers     int
	timeout     time.Duration
	workerLimit uint64
	// The limit that stops a case, which the workers watch.
	memoryLimit uint64
}

func (p *processPool) run(ctx context.Context, cases []*testCase, events chan<- event) {
	runWorkers(p.workers, cases, events, func(plan *schedule) { p.work(ctx, plan, events) })
}

func (p *processPool) work(ctx context.Context, plan *schedule, events chan<- event) {
	var w *child
	defer func() {
		if w != nil {
			w.close()
		}
	}()
	for c := range plan.worker(ctx) {
		events <- event{testCase: c}
		began := time.Now()
		r := c.result()
		var err error
		if w == nil {
			w, err = startChild(ctx, p.command, p.env, p.config)
		}
		alive := false
		if err != nil {
			r.Status, r.Message = Crash, err.Error()
		} else {
			alive = w.run(ctx, c, p, r)
		}
		// A worker that the interrupt stopped, or could not start, says nothing about the case.
		if ctx.Err() != nil {
			return
		}
		r.took(time.Since(began), r.stages)
		events <- event{testCase: c, result: r}
		if alive && p.overLimit(r.Memory) {
			w.close()
			alive = false
		}
		if !alive {
			w = nil
		}
	}
}

// overLimit reports whether a worker that holds memory after a case is to be replaced.
func (p *processPool) overLimit(memory uint64) bool {
	return (p.workerLimit > 0 && memory > p.workerLimit) || (p.memoryLimit > 0 && memory > p.memoryLimit)
}

// child is a worker process. The end of its context stops the process and everything that waits for it.
type child struct {
	cmd       *exec.Cmd
	stop      context.CancelFunc
	stopped   <-chan struct{} // Closed by stop.
	stdin     io.WriteCloser
	enc       *json.Encoder
	responses chan response
	exited    chan struct{}
	stderr    *outputTail
	lastID    int
}

func startChild(ctx context.Context, command, env []string, config *workerConfig) (*child, error) {
	ctx, stop := context.WithCancel(ctx)
	//nolint:gosec // the worker is the command that the runner's caller gives
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Env = append(os.Environ(), env...)
	c := &child{
		cmd: cmd, stop: stop, stopped: ctx.Done(), responses: make(chan response), exited: make(chan struct{}),
		stderr: &outputTail{},
	}
	cmd.Stderr = c.stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		stop()
		return nil, fmt.Errorf("starting a worker: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stop()
		return nil, fmt.Errorf("starting a worker: %w", err)
	}
	if err := cmd.Start(); err != nil {
		stop()
		return nil, fmt.Errorf("starting a worker: %w", err)
	}
	c.stdin, c.enc = stdin, json.NewEncoder(stdin)
	go c.read(stdout)
	if err := c.enc.Encode(config); err != nil {
		c.close()
		return nil, fmt.Errorf("configuring a worker: %w", err)
	}
	return c, nil
}

// read passes the responses of the worker on until its output ends, then waits for it to exit.
func (c *child) read(stdout io.Reader) {
	dec := json.NewDecoder(stdout)
	for {
		var r response
		if dec.Decode(&r) != nil {
			break
		}
		select {
		case c.responses <- r:
		case <-c.stopped: // Nobody takes responses any more.
		}
	}
	close(c.responses)
	// The exit status is read from the process state.
	_ = c.cmd.Wait()
	c.stop()
	close(c.exited)
}

// run runs a case in the worker, fills in how it ended and reports whether the worker is still usable.
func (c *child) run(ctx context.Context, tc *testCase, p *processPool, r *result) bool {
	c.stderr.reset()
	c.lastID++
	if err := c.enc.Encode(request{ID: c.lastID, Path: tc.path, Mode: tc.mode}); err != nil {
		r.Status, r.Message = Crash, c.crash("sending the case: "+err.Error())
		return false
	}
	expired, stopTimer := timeoutAfter(p.timeout)
	defer stopTimer()
	for {
		select {
		case resp, ok := <-c.responses:
			switch {
			case !ok:
				r.Status, r.Message = Crash, c.crash("")
				return false
			case resp.OverLimit && resp.ID == c.lastID:
				c.kill()
				r.Status, r.Memory = Crash, resp.Memory
				r.Message = "the worker held more than the memory limit of " + formatSize(p.memoryLimit)
				return false
			case resp.OverLimit:
				// A report on a request that has ended.
				continue
			case resp.ID != c.lastID:
				r.Status, r.Message = Crash, c.crash(fmt.Sprintf("response %d to request %d", resp.ID, c.lastID))
				return false
			}
			r.Status, r.Message, r.Detail, r.Memory, r.stages = resp.Status, resp.Message, resp.Detail, resp.Memory, resp.stages
			return true
		case <-expired:
			c.kill()
			r.Status, r.Message = Timeout, fmt.Sprintf("no result within %v", p.timeout)
			return false
		case <-ctx.Done():
			c.kill()
			return false
		}
	}
}

// close ends a worker that is waiting for a request.
func (c *child) close() {
	// The worker exits or is killed either way.
	_ = c.stdin.Close()
	select {
	case <-c.exited:
	case <-time.After(exitWait):
		c.kill()
	}
}

func (c *child) kill() {
	c.stop()
	<-c.exited
}

// crash waits for a worker that failed and describes how it ended.
func (c *child) crash(why string) string {
	select {
	case <-c.exited:
	case <-time.After(exitWait):
		c.kill()
	}
	var b strings.Builder
	b.WriteString("the worker ended")
	if state := c.cmd.ProcessState; state != nil {
		b.WriteString(" (")
		b.WriteString(state.String())
		b.WriteString(")")
	}
	if why != "" {
		b.WriteString(", ")
		b.WriteString(why)
	}
	if line := keyLine(c.stderr.String()); line != "" {
		b.WriteString(": ")
		b.WriteString(line)
	}
	return b.String()
}

// keyLine picks the line of a worker's error output that tells why it ended. That is the first line of a Go panic
// or fatal error, or else the last line.
func keyLine(out string) string {
	last := ""
	for line := range strings.Lines(out) {
		line = strings.TrimSpace(line)
		for _, prefix := range []string{"panic:", "fatal error:", "runtime:"} {
			if strings.HasPrefix(line, prefix) {
				return line
			}
		}
		if line != "" {
			last = line
		}
	}
	return last
}

const (
	headSize = 2 << 10
	tailSize = 4 << 10
)

// outputTail keeps the start and the end of a worker's error output for the case it runs.
type outputTail struct {
	mu   sync.Mutex
	head []byte
	tail []byte
}

func (t *outputTail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := len(p)
	if room := headSize - len(t.head); room > 0 {
		k := min(room, len(p))
		t.head = append(t.head, p[:k]...)
		p = p[k:]
	}
	t.tail = append(t.tail, p...)
	if len(t.tail) > 2*tailSize {
		t.tail = append(t.tail[:0], t.tail[len(t.tail)-tailSize:]...)
	}
	return n, nil
}

func (t *outputTail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.head) + string(t.tail)
}

func (t *outputTail) reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.head, t.tail = t.head[:0], t.tail[:0]
}
