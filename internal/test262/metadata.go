// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"slices"
	"strings"
)

// Metadata is the part of a test's frontmatter that decides how the test runs and how it is judged.
type Metadata struct {
	Negative *Negative
	Includes []string
	Flags    []string
	Features []string
}

// Negative is the error that a negative test expects.
type Negative struct {
	Phase Phase
	Type  string
}

func (m *Metadata) HasFlag(name string) bool { return slices.Contains(m.Flags, name) }

// The flags that change how the runner runs a test.
const (
	flagOnlyStrict      = "onlyStrict"
	flagNoStrict        = "noStrict"
	flagModule          = "module"
	flagRaw             = "raw"
	flagAsync           = "async"
	flagCanBlockIsFalse = "CanBlockIsFalse"
)

const (
	frontmatterStart = "/*---"
	frontmatterEnd   = "---*/"
)

// parseMetadata reads the frontmatter of a test. It knows the part of YAML with top-level keys that hold scalars, flow
// lists such as [a, b] or block lists, and the nested map of negative. It skips any other key and the indented text of
// a scalar of several lines.
func parseMetadata(src string) *Metadata {
	meta := &Metadata{}
	_, body, ok := strings.Cut(src, frontmatterStart)
	if !ok {
		return meta
	}
	body, _, ok = strings.Cut(body, frontmatterEnd)
	if !ok {
		return meta
	}
	key := ""
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n") // The line breaks of YAML.
	for line := range strings.Lines(body) {
		line = strings.TrimRight(line, " \t\n")
		text := strings.TrimSpace(line)
		switch {
		case text == "":
		case line[0] != ' ' && line[0] != '\t':
			key = meta.readKey(text)
		case strings.HasPrefix(text, "- "):
			meta.add(key, strings.TrimSpace(text[2:]))
		case key == "negative":
			meta.readNegative(text)
		}
	}
	return meta
}

// readKey reads a line that starts a top-level key and returns the key.
func (m *Metadata) readKey(text string) string {
	key, value, ok := strings.Cut(text, ":")
	if !ok {
		return ""
	}
	key = strings.TrimSpace(key)
	value = strings.TrimSpace(value)
	if list, ok := strings.CutPrefix(value, "["); ok {
		list, _, _ = strings.Cut(list, "]")
		for item := range strings.SplitSeq(list, ",") {
			m.add(key, strings.TrimSpace(item))
		}
		return key
	}
	m.add(key, value)
	return key
}

func (m *Metadata) readNegative(text string) {
	key, value, ok := strings.Cut(text, ":")
	if !ok {
		return
	}
	if m.Negative == nil {
		m.Negative = &Negative{}
	}
	value = strings.TrimSpace(value)
	switch strings.TrimSpace(key) {
	case "phase":
		m.Negative.Phase = Phase(value)
	case "type":
		m.Negative.Type = value
	}
}

func (m *Metadata) add(key, value string) {
	value = strings.Trim(value, `'"`)
	if value == "" {
		return
	}
	switch key {
	case "includes":
		m.Includes = append(m.Includes, value)
	case "flags":
		m.Flags = append(m.Flags, value)
	case "features":
		m.Features = append(m.Features, value)
	}
}

// modes returns the modes in which a test file runs.
func (m *Metadata) modes() []Mode {
	switch {
	case m.HasFlag(flagModule):
		return []Mode{Module}
	case m.HasFlag(flagRaw):
		return []Mode{Raw}
	case m.HasFlag(flagOnlyStrict):
		return []Mode{Strict}
	case m.HasFlag(flagNoStrict):
		return []Mode{NonStrict}
	}
	return []Mode{NonStrict, Strict}
}

// harness returns the names of the harness files that a test evaluates before its own code, in order.
func (m *Metadata) harness() []string {
	if m.HasFlag(flagRaw) {
		return nil
	}
	names := []string{"assert.js", "sta.js"}
	if m.HasFlag(flagAsync) {
		names = append(names, "doneprintHandle.js")
	}
	return append(names, m.Includes...)
}
