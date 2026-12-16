// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tom96da/esgo/internal/feature"
)

var errNoProposals = errors.New("features.txt has no section of proposed language features")

// The headings of the sections of features.txt that the runner reads. A line that starts with "#" and is none of
// these is a comment.
const (
	proposedHeading = "## Proposed language features"
	standardHeading = "## Standard language features"
	harnessHeading  = "## Test-Harness Features"
)

// catalog sorts the names of Test262's features metadata as its features.txt does.
type catalog struct {
	// The names of proposals, in the order of the file.
	proposals []string
	// The names of the functions of $262 that a host may provide.
	harness map[string]bool
	// The names of proposals, as a set.
	isProposal map[string]bool
}

// readCatalog reads the features.txt at the root of a Test262 checkout.
func readCatalog(root string) (*catalog, error) {
	file := filepath.Join(root, "features.txt")
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("reading the features: %w", err)
	}
	c := &catalog{harness: map[string]bool{}, isProposal: map[string]bool{}}
	section, seen := "", false
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSpace(line)
		switch line {
		case proposedHeading, standardHeading, harnessHeading:
			section, seen = line, seen || line == proposedHeading
			continue
		}
		name, _, _ := strings.Cut(line, "#")
		name = strings.TrimSpace(name)
		switch {
		case name == "":
		case section == proposedHeading:
			c.proposals = append(c.proposals, name)
			c.isProposal[name] = true
		case section == harnessHeading:
			c.harness[name] = true
		}
	}
	if !seen {
		return nil, errNoProposals
	}
	return c, nil
}

// proposalGroups returns the enabled proposals in the order of the file, each under the first of its names.
func (c *catalog) proposalGroups(enabled feature.Set) []string {
	var groups []string
	seen := map[feature.Flag]bool{}
	for _, name := range c.proposals {
		if f, ok := feature.Lookup(name); ok && enabled.Has(f) && !seen[f] {
			seen[f] = true
			groups = append(groups, name)
		}
	}
	return groups
}

// groupsOf returns the groups among the enabled proposals that a test needs.
func groupsOf(m *Metadata, groups []string) []string {
	var needed []string
	for _, g := range groups {
		f, _ := feature.Lookup(g)
		for _, name := range m.Features {
			if flag, ok := feature.Lookup(name); ok && flag == f {
				needed = append(needed, g)
				break
			}
		}
	}
	return needed
}

// skip returns why a test does not run when it needs a proposal that is not enabled or a function of $262 that the
// host does not provide, and whether the reason is a proposal.
func (c *catalog) skip(m *Metadata, enabled feature.Set, host map[string]bool) (string, bool) {
	for _, name := range m.Features {
		if f, ok := feature.Lookup(name); c.isProposal[name] && (!ok || !enabled.Has(f)) {
			return fmt.Sprintf("proposal %q is not enabled", name), true
		}
	}
	for _, name := range m.Features {
		if c.harness[name] && !host[name] {
			return fmt.Sprintf("the host does not provide %q", name), false
		}
	}
	return "", false
}
