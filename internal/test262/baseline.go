// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// baseline lists the cases that are not expected to pass, one per line as "<path> <mode> <statuses>", where the
// statuses are separated by commas. A case that it does not list is expected to pass. Lines that start with "#" are
// comments, and empty lines are skipped.
type baseline struct {
	entries map[caseID]*expectation
	// The comments that are not right above an entry, which stay at the top of the file.
	header []string
}

// expectation is what the baseline expects of one case.
type expectation struct {
	statuses []Status
	// The comments right above the entry, which move with it.
	comments []string
}

// baselineError reports a line of a baseline file that cannot be read.
type baselineError struct {
	File string
	Line int
	Msg  string
}

func (e *baselineError) Error() string { return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Msg) }

func newBaseline() *baseline { return &baseline{entries: map[caseID]*expectation{}} }

// readBaseline reads a baseline file. A file that does not exist reads as empty when it is to be written.
func readBaseline(file string, creating bool) (*baseline, error) {
	b := newBaseline()
	data, err := os.ReadFile(file)
	if err != nil {
		if creating && errors.Is(err, fs.ErrNotExist) {
			return b, nil
		}
		return nil, fmt.Errorf("reading the baseline: %w", err)
	}
	var comments []string
	n := 0
	for line := range strings.Lines(string(data)) {
		n++
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			b.header = append(b.header, comments...)
			comments = nil //nolint:prealloc // the comments of the next entry start empty
		case strings.HasPrefix(line, "#"):
			comments = append(comments, line)
		default:
			id, statuses, msg := parseEntry(line)
			if _, ok := b.entries[id]; ok && msg == "" {
				msg = "a second entry of the case"
			}
			if msg != "" {
				return nil, &baselineError{File: file, Line: n, Msg: msg}
			}
			b.entries[id] = &expectation{statuses: statuses, comments: comments}
			comments = nil
		}
	}
	b.header = append(b.header, comments...)
	return b, nil
}

// entryFields is the number of fields of an entry, which are the path, the mode and the statuses.
const entryFields = 3

// parseEntry reads a line of the baseline that is not a comment, and returns why it is invalid when it is.
func parseEntry(line string) (caseID, []Status, string) {
	fields := strings.Fields(line)
	switch {
	case len(fields) < entryFields:
		return caseID{}, nil, "not a path, a mode and statuses"
	case len(fields) > entryFields:
		return caseID{}, nil, "a space in the path or the statuses"
	}
	id := caseID{path: fields[0], mode: parseMode(fields[1])}
	switch id.mode {
	case Strict, NonStrict, Module, Raw:
	default:
		return caseID{}, nil, fmt.Sprintf("unknown mode %q", fields[1])
	}
	var statuses []Status
	for name := range strings.SplitSeq(fields[2], ",") {
		s := Status(name)
		switch {
		case s != Pass && s != Fail && s != Timeout && s != Crash:
			return caseID{}, nil, fmt.Sprintf("unknown status %q", name)
		case slices.Contains(statuses, s):
			return caseID{}, nil, fmt.Sprintf("status %q given twice", name)
		}
		statuses = append(statuses, s)
	}
	return id, statuses, ""
}

// expects reports whether a case ended as the baseline expects. A skipped case is never against it.
func (b *baseline) expects(id caseID, s Status) bool {
	if s == Skip {
		return true
	}
	e, ok := b.entries[id]
	if !ok {
		return s == Pass
	}
	return slices.Contains(e.statuses, s)
}

// judge records on a result what the baseline expects of it.
func (b *baseline) judge(r *result) {
	if e, ok := b.entries[r.id()]; ok {
		r.expected = e.statuses
	}
	r.unexpected = !b.expects(r.id(), r.Status)
}

// update writes the baseline with the outcomes of a run. An entry whose statuses include the outcome stays as it
// is, and an entry of a case that did not run is kept.
func (b *baseline) update(file string, results []*result) error {
	for _, r := range results {
		id := r.id()
		e, ok := b.entries[id]
		switch {
		case r.Status == Skip || b.expects(id, r.Status):
		case r.Status == Pass:
			delete(b.entries, id)
		case ok:
			e.statuses = []Status{r.Status}
		default:
			b.entries[id] = &expectation{statuses: []Status{r.Status}}
		}
	}
	return writeFile(file, b.text())
}

func (b *baseline) text() string {
	ids := make([]caseID, 0, len(b.entries))
	for id := range b.entries {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, caseID.compare)
	var w strings.Builder
	for _, line := range b.header {
		w.WriteString(line)
		w.WriteByte('\n')
	}
	if len(b.header) > 0 && len(ids) > 0 {
		w.WriteString("\n")
	}
	for _, id := range ids {
		e := b.entries[id]
		for _, line := range e.comments {
			w.WriteString(line)
			w.WriteByte('\n')
		}
		fmt.Fprintf(&w, "%s %s %s\n", id.path, id.mode, joinStatuses(e.statuses))
	}
	return w.String()
}
