// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
)

// folder is the unit of the report, the cases of the test files that lie directly in a directory.
type folder struct {
	name    string
	cases   counts
	slow    int
	ms      float64 // The time of its cases in all, which overlap.
	results []*result
	running []runningCase // In the order in which they started.
	endedAt time.Time
}

type runningCase struct {
	*testCase

	began time.Time
}

// newFolders returns the folders of cases by their directories. A folder that other ones lie in has a name that says
// so, which as a pattern selects its tests alone.
func newFolders(cases []*testCase) map[string]*folder {
	folders := map[string]*folder{}
	for _, c := range cases {
		if c.disabled {
			continue
		}
		dirPath := path.Dir(c.path)
		if folders[dirPath] == nil {
			folders[dirPath] = &folder{name: dirPath}
		}
		folders[dirPath].cases.total++
	}
	for dirPath := range folders {
		for parent := path.Dir(dirPath); parent != "."; parent = path.Dir(parent) {
			if outer := folders[parent]; outer != nil {
				outer.name = parent + "/*.js"
			}
		}
	}
	return folders
}

func (dir *folder) ended() bool { return dir.cases.ended() == dir.cases.total }

func (dir *folder) end(r *result) {
	dir.cases.count(r)
	dir.results = append(dir.results, r)
	dir.ms += r.MS
	if r.MS > slowCaseMS {
		dir.slow++
	}
}

func (dir *folder) stopRunning(c *testCase) {
	dir.running = slices.DeleteFunc(dir.running, func(r runningCase) bool { return r.testCase == c })
}

// folderLine returns the line of a folder, with the cases that have ended when not all have.
func (p palette) folderLine(dir *folder) string {
	mark, tests := p.green(markPass), fmt.Sprintf("%d tests", dir.cases.total)
	switch {
	case !dir.ended():
		mark, tests = p.bold(p.yellow(markRunning)), fmt.Sprintf("%d/%d tests", dir.cases.ended(), dir.cases.total)
	case dir.cases.failed > 0:
		mark = p.red(markRunning)
	case dir.cases.skipped == dir.cases.total:
		mark = p.dim(p.gray(markSkip))
	}
	if dir.cases.total == 1 {
		tests = strings.TrimSuffix(tests, "s")
	}
	parts := append([]string{p.dim(tests)}, countParts(
		countPart{dir.cases.failed, "failed", p.red},
		countPart{dir.cases.expectedFail, "expected fail", p.cyan},
		countPart{dir.cases.skipped, "skipped", p.yellow},
		countPart{dir.slow, "slow", p.yellow},
	)...)
	line := " " + mark + " " + dir.name + " " + p.dim("(") + strings.Join(parts, p.dim(" | ")) + p.dim(")")
	switch {
	case dir.slow > 0:
		line += p.yellow(" " + formatTime(dir.ms))
	case dir.ms > 0:
		line += p.green(" " + formatTime(dir.ms))
	}
	return line
}

// runningFolderLine returns the line of a folder in the list of those that are running.
func (p palette) runningFolderLine(dir *folder) string {
	return " " + p.bold(p.yellow(markRunning)) + " " + dir.name +
		p.dim(fmt.Sprintf(" %d/%d", dir.cases.ended(), dir.cases.total))
}

// runningLine returns the line of a case that has not ended, below the line of its folder.
func (p palette) runningLine(c runningCase) string {
	took := formatTime(milliseconds(time.Since(c.began)))
	name := p.caseName(path.Base(c.path), c.mode)
	return " " + p.bold(p.yellow(markRunning)) + " " + name + p.yellow(" "+took)
}
