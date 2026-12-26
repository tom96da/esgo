// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	progressInterval = 100 * time.Millisecond // How often the progress is redrawn.
	endedShown       = time.Second            // How long a folder that ended stays shown, as short ones would flicker.
)

// The control sequences that draw the progress over itself.
const (
	cursorUp    = "\x1b[%dA"
	eraseBelow  = "\r\x1b[J"
	autoWrapOff = "\x1b[?7l"
	autoWrapOn  = "\x1b[?7h"
)

// What comes between these two appears at once, so that nothing flickers.
const (
	updateBegin = "\x1b[?2026h"
	updateEnd   = "\x1b[?2026l"
)

var controlSequence = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// progress shows on the error output how far a run is when that is a terminal, as the folders that are running and the
// summary as it stands.
type progress struct {
	out      io.Writer
	color    palette
	terminal bool
	tally    *tally
	running  []*folder // Those that started and have not ended.
	ended    []*folder // Those that ended and may still be shown, the last at the end.
	rows     int       // The most folders shown at once.
	left     int       // The folders that have not ended.
	began    time.Time
	lines    int // The lines on the terminal now.
}

func newProgress(out io.Writer, color Color) *progress {
	return &progress{out: out, color: newPalette(out, color), terminal: isTerminal(out), tally: newTally()}
}

// track keeps track of the cases that are running in the folder dir.
func (p *progress) track(e event, dir *folder) {
	if e.result != nil {
		dir.stopRunning(e.testCase)
		return
	}
	dir.running = append(dir.running, runningCase{testCase: e.testCase, began: time.Now()})
	if !slices.Contains(p.running, dir) {
		p.running = append(p.running, dir)
	}
}

func (p *progress) end(dir *folder) {
	p.running = slices.DeleteFunc(p.running, func(other *folder) bool { return other == dir })
	p.left--
	if p.left <= p.rows {
		// No other folder takes the row any more. The line that the folder prints takes its place instead, which a
		// folder shown for a while longer would leave as a gap.
		p.ended = nil
		return
	}
	dir.endedAt = time.Now()
	p.ended = append(p.ended, dir)
}

// draw writes text, whole lines for out, above the progress and draws it again as it stands. The progress keeps its
// height and its place. Lines that it no longer needs stay empty above it until text fills them. A line of it that is
// too wide is cut, as a wrapped one would take more lines than are erased.
func (p *progress) draw(text string, out io.Writer) {
	if !p.terminal {
		fmt.Fprint(out, text)
		return
	}
	summary := []string{
		"",
		p.color.titled("Test Files", p.tally.files.format(p.color)),
		p.color.titled("Tests", p.tally.cases.format(p.color)),
		p.color.titled("Start at", p.began.Format(time.TimeOnly)),
		p.color.titled("Duration", formatTime(milliseconds(time.Since(p.began)))),
	}
	height, width := terminalSize(p.out)
	lines := append(p.folderLines(height-len(summary)), summary...)
	lines = lines[max(len(lines)-height, 0):]
	empty := min(p.lines, height) - len(lines)
	if isTerminal(out) {
		empty -= linesOf(text, width)
	}
	empty = max(empty, 0)
	fmt.Fprint(p.out, updateBegin+p.erase())
	fmt.Fprint(out, text)
	fmt.Fprint(p.out, strings.Repeat("\n", empty)+autoWrapOff+strings.Join(lines, "\n")+autoWrapOn+updateEnd)
	p.lines = empty + len(lines)
}

// linesOf returns how many lines text takes on a terminal of width columns.
func linesOf(text string, width int) int {
	n := 0
	for line := range strings.Lines(controlSequence.ReplaceAllString(text, "")) {
		n += max((utf8.RuneCountInString(strings.TrimSuffix(line, "\n"))+width-1)/width, 1)
	}
	return n
}

func (p *progress) clear() {
	if p.terminal {
		fmt.Fprint(p.out, p.erase())
		p.lines = 0
	}
}

func (p *progress) erase() string {
	if p.lines > 1 {
		return fmt.Sprintf(cursorUp, p.lines-1) + eraseBelow
	}
	return eraseBelow
}

// folderLines returns the lines of the folders, at most height. Folders that ended just now fill the rows that are
// free.
func (p *progress) folderLines(height int) []string {
	room := height - 1
	if room <= 0 {
		return nil
	}
	shown, more := slices.Clone(p.running), 0
	if len(shown) > room {
		more = len(shown) - room + 1
		shown = shown[:room-1]
	}
	p.rows = min(max(p.rows, len(p.running)), room)
	p.ended = slices.DeleteFunc(p.ended, func(dir *folder) bool { return time.Since(dir.endedAt) >= endedShown })
	if free := p.rows - len(p.running); free > 0 {
		shown = append(shown, p.ended[max(len(p.ended)-free, 0):]...)
	}
	slices.SortFunc(shown, func(a, b *folder) int { return strings.Compare(a.name, b.name) })
	lines := []string{""}
	for _, dir := range shown {
		lines = append(lines, p.color.runningFolderLine(dir))
	}
	if more > 0 {
		lines = append(lines, p.color.dim(fmt.Sprintf("   and %d more", more)))
	}
	return lines
}
