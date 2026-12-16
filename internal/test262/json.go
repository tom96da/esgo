// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"encoding/json"
	"fmt"
	"strings"
)

// jsonReport is the JSON form of a run. Test suites are test files, and tests are cases.
type jsonReport struct {
	NumTotalTestSuites   int        `json:"numTotalTestSuites"`
	NumPassedTestSuites  int        `json:"numPassedTestSuites"`
	NumFailedTestSuites  int        `json:"numFailedTestSuites"`
	NumPendingTestSuites int        `json:"numPendingTestSuites"`
	NumTotalTests        int        `json:"numTotalTests"`
	NumPassedTests       int        `json:"numPassedTests"`
	NumFailedTests       int        `json:"numFailedTests"`
	NumPendingTests      int        `json:"numPendingTests"`
	StartTime            int64      `json:"startTime"`
	Success              bool       `json:"success"`
	TestResults          []jsonFile `json:"testResults"`
}

type jsonFile struct {
	Name             string     `json:"name"`
	Status           string     `json:"status"`
	AssertionResults []jsonCase `json:"assertionResults"`
}

// jsonCase is a case. Tags are its groups when a proposal is enabled.
type jsonCase struct {
	FullName        string   `json:"fullName"`
	Title           string   `json:"title"`
	Status          string   `json:"status"`
	Duration        float64  `json:"duration,omitempty"`
	FailureMessages []string `json:"failureMessages"`
	Tags            []string `json:"tags,omitempty"`
}

// The statuses of a case in the JSON form.
const (
	jsonPassed  = "passed"
	jsonFailed  = "failed"
	jsonSkipped = "skipped"
)

func (rep *reporter) writeJSON(s *summary) error {
	t := s.tally(everyCase)
	// A file or a run that did not end counts as failed, and a case that did not as pending.
	files, cases := &t.files, &t.cases
	out := jsonReport{
		NumTotalTestSuites:   files.total,
		NumPassedTestSuites:  files.passed,
		NumFailedTestSuites:  files.total - files.passed - files.skipped,
		NumPendingTestSuites: files.skipped,
		NumTotalTests:        cases.total,
		NumPassedTests:       cases.passed + cases.expectedFail,
		NumFailedTests:       cases.failed,
		NumPendingTests:      cases.total - cases.passed - cases.expectedFail - cases.failed,
		StartTime:            s.began.UnixMilli(),
		Success:              cases.failed == 0 && s.stopped == "",
		TestResults:          []jsonFile{},
	}
	for _, r := range s.results {
		if n := len(out.TestResults); n == 0 || out.TestResults[n-1].Name != r.Path {
			status := jsonPassed
			if t.byPath[r.Path].left > 0 {
				status = jsonFailed
			}
			out.TestResults = append(out.TestResults, jsonFile{Name: r.Path, Status: status})
		}
		file := &out.TestResults[len(out.TestResults)-1]
		if r.unexpected {
			file.Status = jsonFailed
		}
		file.AssertionResults = append(file.AssertionResults, rep.jsonCase(r))
	}
	if err := json.NewEncoder(rep.out).Encode(out); err != nil {
		return fmt.Errorf("writing the report: %w", err)
	}
	return nil
}

func (rep *reporter) jsonCase(r *result) jsonCase {
	out := jsonCase{
		FullName: r.id().String(), Title: string(r.Mode), Status: jsonPassed, Duration: r.MS, FailureMessages: []string{},
	}
	switch {
	case r.unexpected:
		out.Status = jsonFailed
	case r.Status == Skip:
		out.Status = jsonSkipped
	}
	if r.Message != "" && r.Status != Skip {
		out.FailureMessages = append(out.FailureMessages, strings.TrimSuffix(r.Message+"\n"+r.Detail, "\n"))
	}
	if rep.grouped {
		out.Tags = r.testCase.groupNames()
	}
	return out
}
