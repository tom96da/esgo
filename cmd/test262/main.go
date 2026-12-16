// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Command test262 runs the tests of Test262 through esgo.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"

	"github.com/tom96da/esgo/internal/test262"
)

// workerEnv marks a process that the driver started as a worker.
const workerEnv = "ESGO_TEST262_WORKER"

// The exit statuses of the command.
const (
	exitPass        = 0
	exitFail        = 1
	exitError       = 2
	exitInterrupted = 130
)

func main() {
	if os.Getenv(workerEnv) != "" {
		os.Exit(serveWorker())
	}
	os.Exit(run(os.Args[1:]))
}

// run runs the command with the arguments that follow the program's name and returns its exit status.
func run(args []string) int {
	opts, err := parseOptions(args)
	if err != nil {
		printError(err)
		fmt.Fprintf(os.Stderr, "Run %s --help for the usage.\n", programName())
		return exitError
	}
	if opts.help {
		return exitPass
	}
	for _, w := range opts.warnings {
		warn(w)
	}
	runner, err := completeOptions(opts.runnerOptions())
	if err != nil {
		printError(err)
		return exitError
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	outcome, err := test262.Run(ctx, esgo{}, runner)
	if err != nil {
		printError(err)
		return exitError
	}
	switch outcome {
	case test262.Expected:
		return exitPass
	case test262.NoTests:
		fmt.Fprintf(os.Stderr, "%s: no test matched\n", programName())
		return exitFail
	case test262.Interrupted:
		return exitInterrupted
	case test262.Unexpected:
	}
	return exitFail
}

// completeOptions adds what the command decides to the runner's options, which are its output, its warnings, the
// command that starts a worker and the cache of results.
func completeOptions(runner *test262.Options) (*test262.Options, error) {
	runner.Stdout, runner.Stderr, runner.Warn = os.Stdout, os.Stderr, warn
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("finding the worker executable: %w", err)
	}
	runner.WorkerCommand, runner.WorkerEnv = []string{exe}, []string{workerEnv + "=1"}
	if runner.CacheFile, err = cacheFile(); err != nil {
		warn(err)
	}
	return runner, nil
}

// serveWorker runs this process as a worker of the process pool, on its standard input and output.
func serveWorker() int {
	out := os.Stdout
	// Keeps output of the engine off the channel of responses.
	os.Stdout = os.Stderr
	// The driver stops its workers when it is interrupted, and a worker that died of the signal would count as a
	// crash.
	signal.Ignore(os.Interrupt)
	if err := test262.ServeWorker(esgo{}, os.Stdin, out); err != nil {
		printError(err)
		return exitError
	}
	return exitPass
}

func programName() string { return filepath.Base(os.Args[0]) }

func printError(err error) { fmt.Fprintf(os.Stderr, "%s: %v\n", programName(), err) }

func warn(err error) { fmt.Fprintf(os.Stderr, "%s: warning: %v\n", programName(), err) }

// cacheFile is where the record of the last runs is kept as the cache of times and memory. It is apart for each
// program, so that runners of different engines do not mix.
func cacheFile() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("finding the cache: %w", err)
	}
	program := ""
	if info, ok := debug.ReadBuildInfo(); ok {
		program = info.Path
	}
	if program == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", fmt.Errorf("finding the cache: %w", err)
		}
		program = filepath.Base(exe)
	}
	return filepath.Join(dir, "esgo", "test262", filepath.FromSlash(program), "results.jsonl"), nil
}
