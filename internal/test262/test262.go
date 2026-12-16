// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package test262 runs Test262 through an engine, in a pool of worker processes or of goroutines.
package test262

import (
	"time"

	"github.com/tom96da/esgo/internal/feature"
)

// Engine runs tests for the runner and declares what it can run. The proposals it implements are the flags of
// package feature. The driver reads its declarations to decide which tests to skip, and each worker asks it to run
// tests one at a time. In the goroutine pool, the workers call Run from several goroutines at once.
type Engine interface {
	// HostFeatures returns the functions of $262 that the engine's host provides, by their names among the
	// Test-Harness Features of Test262's features.txt.
	HostFeatures() []string
	// HasIntl reports whether the engine implements ECMA-402.
	HasIntl() bool
	// Run runs one test in a new realm and returns how it ended.
	Run(t *Test) Result
}

// Mode is one way of running a test file, as its flags allow.
type Mode string

// The modes of a test file.
const (
	Strict    Mode = "strict"
	NonStrict Mode = "non-strict"
	Module    Mode = "module"
	Raw       Mode = "raw"
)

// sloppyMode is an alias of NonStrict.
const sloppyMode = "sloppy"

// parseMode reads the name of a mode, where "sloppy" names the non-strict mode.
func parseMode(name string) Mode {
	if name == sloppyMode {
		return NonStrict
	}
	return Mode(name)
}

// UnmarshalText reads the mode of a record of results.
func (m *Mode) UnmarshalText(text []byte) error {
	*m = parseMode(string(text))
	return nil
}

// Test is a case as an engine gets it, a test file in one mode.
type Test struct {
	// Path is relative to Test262's test/ directory, with forward slashes.
	Path string
	// File is the absolute path of the file, against which module specifiers resolve.
	File string
	// Mode is one of the modes that the file's flags allow. A file without such flags runs twice, in non-strict and in
	// strict mode.
	Mode Mode
	// Source is the text to run, with the strict-mode directive prepended in strict mode.
	Source string
	// Harness lists the harness files to evaluate before the test, in order, and is empty for a raw test.
	Harness []Include
	// Metadata is read from the frontmatter between /*--- and ---*/.
	Metadata *Metadata
	// Features are the proposals enabled for the run.
	Features feature.Set
	// CanBlock is the value of the agent's [[CanBlock]] that the test's flags ask for, and true when they ask for
	// none.
	CanBlock bool
}

// Include is a file of Test262's harness/ directory. Its Source is the same string for every test that a worker
// runs, so an engine may keep what it compiled from it by Name.
type Include struct {
	Name   string
	Source string
}

// Result is how a test ended in an engine. The runner judges it against the test's metadata.
type Result struct {
	// Error is the uncaught exception, or nil when the test completed normally.
	Error *Error
	// Printed holds the arguments of the test's calls to print, converted to strings.
	Printed []string
	// Fault, when not empty, fails the test whatever its metadata expects. It reports a failure outside the test's
	// own code, such as a harness file that did not compile or threw.
	Fault string
	// Setup is the time that Run took before the test's own code, such as for the harness files, and 0 when the engine
	// does not tell.
	Setup time.Duration
}

// Error is an uncaught exception.
type Error struct {
	// Phase is the phase of interpretation in which it was thrown.
	Phase Phase
	// Type is the name of the constructor of the thrown value, such as "SyntaxError".
	Type string
	// Message is the message of the thrown value.
	Message string
}

// Phase is a phase of interpretation, as named by the negative metadata.
type Phase string

// The phases of interpretation, in their order.
const (
	Parse      Phase = "parse"
	Resolution Phase = "resolution"
	Runtime    Phase = "runtime"
)
