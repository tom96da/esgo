// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"fmt"
	"io"
	"iter"
	"path"
	"slices"
	"strings"
	"time"
)

// The width of the titles of the summary.
const titleWidth = 11

// slowCaseMS is the time from which a case counts as slow, in milliseconds.
const slowCaseMS = 300

// caseIndent sets the line of a case off from the line of its folder.
const caseIndent = "  "

// The marks of a case by how it ended.
const (
	markPass    = "\u2713"
	markFail    = "\u00d7"
	markSkip    = "\u2193"
	markNext    = "\u2192"
	markRunning = "\u276f"
)

// summary is what a run found.
type summary struct {
	cases   []*testCase
	results []*result // Of the cases that ended or were skipped, sorted by path and mode.
	// The groups of cases, the standard group first and then the enabled proposals, or nil when no proposal is
	// enabled.
	groups  []string
	began   time.Time
	elapsed time.Duration
	// Why the run ended before every case ran, or "".
	stopped string
	// The changes from the record to compare with, and its name.
	changes  []change
	compared string
}

// inGroup selects the cases that count under a group, or every one when the group is "". The cases that need a
// proposal that is not enabled count under none.
func inGroup(group string) func(*testCase) bool {
	return func(c *testCase) bool {
		return !c.disabled && (group == "" || slices.Contains(c.groupNames(), group))
	}
}

func notEnabled(c *testCase) bool { return c.disabled }

func everyCase(*testCase) bool { return true }

// reporter shows a run as it goes and at its end. The default form shows a line for each folder of tests once its cases
// have ended, and below it every case of a folder that failed or that is the only one. It shows the progress on a
// terminal and ends with a summary. The JSON form writes the whole run as one JSON value at its end.
type reporter struct {
	out      io.Writer
	lines    strings.Builder // The lines not yet written, which saves drawing the progress again for each.
	color    palette
	folders  map[string]*folder
	progress *progress
	json     bool
	// Whether the lines of cases are tagged with their groups.
	grouped bool
}

func newReporter(opts *Options, grouped bool) *reporter {
	rep := &reporter{
		out: opts.Stdout, color: newPalette(opts.Stdout, opts.Color), progress: newProgress(opts.Stderr, opts.Color),
		json: opts.Reporter == ReporterJSON, grouped: grouped,
	}
	if rep.json || opts.NoProgress {
		rep.progress.terminal = false
	}
	return rep
}

// start announces the cases of a run that began at the time began.
func (rep *reporter) start(began time.Time, cases []*testCase) {
	rep.folders = newFolders(cases)
	rep.progress.began, rep.progress.left = began, len(rep.folders)
	for _, c := range cases {
		if !c.disabled {
			rep.progress.tally.expect(c.path)
		}
	}
}

// follow gives the events that end a case, and shows the progress in between.
func (rep *reporter) follow(events <-chan event) iter.Seq[event] {
	return func(yield func(event) bool) {
		ticker := time.NewTicker(progressInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				rep.progress.draw(rep.gathered(), rep.out)
			case e, ok := <-events:
				if !ok {
					return
				}
				rep.progress.track(e, rep.folders[path.Dir(e.testCase.path)])
				if e.result != nil && !yield(e) {
					return
				}
			}
		}
	}
}

func (rep *reporter) report(r *result) {
	if r.testCase.disabled {
		return
	}
	rep.progress.tally.end(r)
	dir := rep.folders[path.Dir(r.Path)]
	dir.end(r)
	if dir.ended() {
		rep.progress.end(dir)
		if !rep.json {
			rep.printFolder(dir)
		}
	}
}

// gathered returns the lines not yet written, which count as written then.
func (rep *reporter) gathered() string {
	defer rep.lines.Reset()
	return rep.lines.String()
}

// printFolder prints the line of a folder, with its cases when one failed or when no other folder runs. When the run
// stopped before the folder ended, the cases that it stopped follow.
func (rep *reporter) printFolder(dir *folder) {
	fmt.Fprintln(&rep.lines, rep.color.folderLine(dir))
	if dir.cases.failed > 0 || len(rep.folders) == 1 {
		sortResults(dir.results)
		for _, r := range dir.results {
			rep.printCase(r)
		}
	}
	for _, c := range dir.running {
		fmt.Fprintln(&rep.lines, caseIndent+rep.color.runningLine(c))
	}
}

// printCase prints the line of a case and, for one that did not pass, the first line of its message.
func (rep *reporter) printCase(r *result) {
	c := rep.color
	fmt.Fprintln(&rep.lines, caseIndent+c.caseLine(r, rep.grouped))
	detail := firstLine(r.Message)
	if r.unexpected && r.Status == Pass {
		detail = "passed, but the baseline expects " + joinStatuses(r.expected)
	}
	if detail != "" {
		detail = caseIndent + "   " + markNext + " " + detail
		if r.unexpected {
			fmt.Fprintln(&rep.lines, c.red(detail))
		} else {
			fmt.Fprintln(&rep.lines, c.dim(detail))
		}
	}
}

// caseName returns the name of a case, with what names its test.
func (p palette) caseName(test string, mode Mode) string { return test + p.dim(" > ") + string(mode) }

// caseLine returns the line of a case that ended below the line of its folder, with the names of its groups when
// grouped is set.
func (p palette) caseLine(r *result, grouped bool) string {
	var name strings.Builder
	if grouped {
		for _, g := range r.testCase.groupNames() {
			name.WriteString(p.label(g))
		}
	}
	name.WriteString(p.caseName(path.Base(r.Path), r.Mode))
	var line string
	switch {
	case r.unexpected:
		line = p.red(" " + markFail + " " + name.String())
	case r.Status == Skip:
		line = " " + p.dim(p.gray(markSkip)) + " " + name.String()
	case r.MS > slowCaseMS:
		line = " " + p.yellow(p.dim(markPass)) + " " + name.String()
	default:
		line = " " + p.green(markPass) + " " + name.String()
	}
	if r.MS > 0 {
		line += p.caseTime(r.MS)
	}
	if !r.unexpected && r.Status.failed() {
		line += p.cyan(" (expected " + string(r.Status) + ")")
	}
	return line
}

// caseTime formats the time of a case in green, or in yellow when it was slow.
func (p palette) caseTime(ms float64) string {
	text := fmt.Sprintf(" %.0f", ms) + p.dim("ms")
	if ms > slowCaseMS {
		return p.yellow(text)
	}
	return p.green(text)
}

func (rep *reporter) finish(s *summary) error {
	if rep.json {
		return rep.writeJSON(s)
	}
	if s.stopped != "" {
		for _, dir := range rep.progress.running {
			rep.printFolder(dir)
		}
	}
	rep.progress.clear()
	fmt.Fprint(rep.out, rep.gathered())
	rep.printChanges(s)
	rep.printSummary(s)
	return nil
}

// printChanges prints the cases whose status or message changed from the record to compare with.
func (rep *reporter) printChanges(s *summary) {
	if s.compared == "" {
		return
	}
	p := rep.color
	fmt.Fprintf(rep.out, "\n Changes from %s %s\n", s.compared, p.gray(fmt.Sprintf("(%d)", len(s.changes))))
	for _, c := range s.changes {
		before, message := p.dim("none"), ""
		if c.before != nil {
			before, message = p.statusText(c.before.Status), c.before.Message
		}
		fmt.Fprintf(rep.out, "   %s %s %s  %s\n", before, p.dim(markNext), p.statusText(c.after.Status),
			p.caseName(c.after.Path, c.after.Mode))
		if message != c.after.Message {
			if message != "" {
				fmt.Fprintln(rep.out, p.red("     - "+firstLine(message)))
			}
			if c.after.Message != "" {
				fmt.Fprintln(rep.out, p.green("     + "+firstLine(c.after.Message)))
			}
		}
	}
}

// statusText colors a pass green, a skip yellow and any other status red.
func (p palette) statusText(s Status) string {
	switch s {
	case Pass:
		return p.green(string(s))
	case Fail, Timeout, Crash:
	case Skip:
		return p.yellow(string(s))
	}
	return p.red(string(s))
}

// printSummary prints the lines of test files and of tests, once for all cases or once for each group under its
// name, and then the time.
func (rep *reporter) printSummary(s *summary) {
	fmt.Fprintln(rep.out)
	groups := s.groups
	if groups == nil {
		groups = []string{""}
	}
	for _, g := range groups {
		if g != "" {
			fmt.Fprintln(rep.out, " "+strings.TrimSuffix(rep.color.label(g), " "))
		}
		t := s.tally(inGroup(g))
		rep.printTitled("Test Files", t.files.format(rep.color))
		rep.printTitled("Tests", t.cases.format(rep.color))
	}
	if t := s.tally(notEnabled); t.cases.total > 0 {
		rep.printTitled("Proposals", rep.color.yellow(fmt.Sprintf("%d tests", t.cases.total))+
			fmt.Sprintf(" in %d files not run because their proposals are not enabled", t.files.total))
	}
	if s.stopped != "" {
		rep.printTitled("Stopped", s.stopped)
	}
	rep.printTitled("Start at", s.began.Format(time.TimeOnly))
	duration := formatTime(milliseconds(s.elapsed))
	if shares := stageShares(s.results); shares != "" {
		duration += rep.color.dim(" (" + shares + ")")
	}
	rep.printTitled("Duration", duration)
}

func (rep *reporter) printTitled(title, text string) {
	fmt.Fprintln(rep.out, rep.color.titled(title, text))
}

// titled returns a line of the summary.
func (p palette) titled(title, text string) string {
	return p.dim(fmt.Sprintf("%*s", titleWidth, title)) + "  " + text
}

// formatTime formats a time in milliseconds, in seconds with two decimals above one second.
func formatTime(ms float64) string {
	if ms > float64(time.Second/time.Millisecond) {
		return fmt.Sprintf("%.2fs", ms/float64(time.Second/time.Millisecond))
	}
	return fmt.Sprintf("%.0fms", ms)
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}
