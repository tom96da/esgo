// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"slices"
	"strings"
)

// Status is the outcome of a case.
type Status string

// The outcomes of a case. Fail, Timeout and Crash are failures.
const (
	Pass    Status = "pass"
	Fail    Status = "fail"
	Timeout Status = "timeout"
	Crash   Status = "crash"
	Skip    Status = "skip"
)

func (s Status) failed() bool { return s == Fail || s == Timeout || s == Crash }

func joinStatuses(statuses []Status) string {
	names := make([]string, len(statuses))
	for i, s := range statuses {
		names[i] = string(s)
	}
	return strings.Join(names, ",")
}

const (
	asyncComplete = "Test262:AsyncTestComplete"
	asyncFailure  = "Test262:AsyncTestFailure:"
)

// judge decides the outcome of a case from how it ended and what its metadata expects.
func judge(t *Test, r *Result) (Status, string) {
	switch {
	case r.Fault != "":
		return Fail, r.Fault
	case t.Metadata.Negative != nil:
		return judgeNegative(t.Metadata.Negative, r.Error)
	case r.Error != nil:
		return Fail, "uncaught " + describe(r.Error.Type, r.Error.Phase) + ": " + r.Error.Message
	case t.Metadata.HasFlag(flagAsync):
		return judgeAsync(r.Printed)
	}
	return Pass, ""
}

func judgeNegative(want *Negative, got *Error) (Status, string) {
	expected := "expected " + describe(want.Type, want.Phase)
	switch {
	case got == nil:
		return Fail, expected + ", but the test completed normally"
	case got.Type != want.Type || got.Phase != want.Phase:
		return Fail, expected + ", got " + describe(got.Type, got.Phase) + ": " + got.Message
	}
	return Pass, ""
}

// judgeAsync judges an asynchronous test by what it printed, as doneprintHandle.js reports the end of the test.
func judgeAsync(printed []string) (Status, string) {
	for _, line := range printed {
		if strings.HasPrefix(line, asyncFailure) {
			return Fail, line
		}
	}
	if !slices.Contains(printed, asyncComplete) {
		return Fail, "the asynchronous test did not print " + asyncComplete
	}
	return Pass, ""
}

func describe(errorType string, phase Phase) string {
	return errorType + " in the " + string(phase) + " phase"
}
