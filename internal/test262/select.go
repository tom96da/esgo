// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/tom96da/esgo/internal/feature"
)

// testCase is one test file in one mode, as the driver schedules it.
type testCase struct {
	path       string
	mode       Mode
	skipReason string
	// The enabled proposals that the test needs, under their group names.
	groups []string
	// Whether the test is skipped as it needs a proposal that is not enabled.
	disabled bool
}

func (c *testCase) result() *result {
	return &result{Path: c.path, Mode: c.mode, testCase: c}
}

// standardGroup names the cases that need no enabled proposal.
const standardGroup = "standard"

// groupNames returns the groups that a case counts under.
func (c *testCase) groupNames() []string {
	if len(c.groups) == 0 {
		return []string{standardGroup}
	}
	return c.groups
}

// caseID names a test file in one of its modes.
type caseID struct {
	path string
	mode Mode
}

func (id caseID) String() string { return id.path + " > " + string(id.mode) }

// compare orders cases by path and then by mode.
func (id caseID) compare(other caseID) int {
	return cmp.Or(strings.Compare(id.path, other.path), strings.Compare(string(id.mode), string(other.mode)))
}

// findTests lists the test files under the test/ directory of a Test262 checkout that the selection matches, as
// paths relative to test/ in lexical order. Files whose names contain _FIXTURE are not tests.
func findTests(root string, sel *selection) ([]string, error) {
	dir := filepath.Join(root, "test")
	var paths []string
	err := filepath.WalkDir(dir, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".js" || strings.Contains(entry.Name(), "_FIXTURE") {
			return nil
		}
		rel, err := filepath.Rel(dir, file)
		if err != nil {
			return fmt.Errorf("test file: %w", err)
		}
		if rel = filepath.ToSlash(rel); sel.match(rel) {
			paths = append(paths, rel)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("listing the tests: %w", err)
	}
	return paths, nil
}

// planCases reads the metadata of each test file and returns its cases with the reason to skip each and the groups
// each counts under.
func planCases(root string, paths []string, enabled feature.Set, cat *catalog, engine Engine) ([]*testCase, error) {
	groups := cat.proposalGroups(enabled)
	host := map[string]bool{}
	for _, name := range engine.HostFeatures() {
		host[name] = true
	}
	cases := make([]*testCase, 0, len(paths))
	for _, rel := range paths {
		src, err := readTest(root, rel)
		if err != nil {
			return nil, err
		}
		meta := parseMetadata(src)
		skip, disabled := cat.skip(meta, enabled, host)
		if skip == "" && !engine.HasIntl() && needsIntl(rel) {
			skip = "the engine has no Intl"
		}
		of := groupsOf(meta, groups)
		for _, mode := range meta.modes() {
			cases = append(cases, &testCase{path: rel, mode: mode, skipReason: skip, groups: of, disabled: disabled})
		}
	}
	return cases, nil
}

// needsIntl reports whether a test is under a directory of ECMA-402's tests, which need Intl.
func needsIntl(path string) bool {
	for segment := range strings.SplitSeq(path, "/") {
		if segment == "intl402" || segment == "Intl402" {
			return true
		}
	}
	return false
}

// testFile returns the path of the file of the test rel.
func testFile(root, rel string) string { return filepath.Join(root, "test", filepath.FromSlash(rel)) }

func readTest(root, rel string) (string, error) {
	b, err := os.ReadFile(testFile(root, rel))
	if err != nil {
		return "", fmt.Errorf("reading a test: %w", err)
	}
	return string(b), nil
}
