// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	errEmptyPattern = errors.New("empty pattern")
	errBraces       = errors.New("unbalanced braces")
)

// pattern selects test files by their path under test/. A pattern with a wildcard is a glob that matches a path
// or one of its directories, and a pattern without one matches any path that contains it.
type pattern struct {
	text    string
	glob    *regexp.Regexp
	exclude bool
}

func parsePattern(arg string) (*pattern, error) {
	text, exclude := strings.CutPrefix(arg, "!")
	if text == "" {
		return nil, fmt.Errorf("%w: %q", errEmptyPattern, arg)
	}
	p := &pattern{text: text, exclude: exclude}
	if strings.ContainsAny(text, "*?{") {
		glob, err := compileGlob(strings.TrimSuffix(text, "/"))
		if err != nil {
			return nil, fmt.Errorf("parse the pattern %q: %w", arg, err)
		}
		p.glob = glob
	}
	return p, nil
}

func (p *pattern) match(path string) bool {
	if p.glob != nil {
		return p.glob.MatchString(path)
	}
	return strings.Contains(path, p.text)
}

// compileGlob turns a glob into a regular expression over a whole path. A "*" matches within one segment, "**"
// matches any number of segments, "?" matches one character other than "/", and "{a,b}" matches either
// alternative. The expression also matches the paths under a directory that the glob matches.
func compileGlob(glob string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteString("^")
	depth := 0
	for i := 0; i < len(glob); i++ {
		switch c := glob[i]; c {
		case '*':
			i += writeStar(&b, glob[i:]) - 1
		case '?':
			b.WriteString("[^/]")
		case '{':
			depth++
			b.WriteString("(?:")
		case '}':
			if depth == 0 {
				return nil, errBraces
			}
			depth--
			b.WriteString(")")
		case ',':
			if depth > 0 {
				b.WriteString("|")
			} else {
				b.WriteString(",")
			}
		default:
			b.WriteString(regexp.QuoteMeta(glob[i : i+1]))
		}
	}
	if depth != 0 {
		return nil, errBraces
	}
	b.WriteString("(?:/.*)?$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, fmt.Errorf("compile the glob: %w", err)
	}
	return re, nil
}

// writeStar writes the expression of the stars that start rest and returns how many bytes of rest it consumed.
func writeStar(b *strings.Builder, rest string) int {
	switch {
	case strings.HasPrefix(rest, "**/"):
		b.WriteString("(?:.*/)?")
		return len("**/")
	case strings.HasPrefix(rest, "**"):
		b.WriteString(".*")
		return len("**")
	}
	b.WriteString("[^/]*")
	return len("*")
}

// selection is the set of test files that the patterns select. A file is selected when an including pattern
// matches it and no excluding pattern does. Without including patterns, every file is included.
type selection struct {
	include []*pattern
	exclude []*pattern
}

func newSelection(args []string) (*selection, error) {
	s := &selection{}
	for _, arg := range args {
		p, err := parsePattern(arg)
		if err != nil {
			return nil, err
		}
		if p.exclude {
			s.exclude = append(s.exclude, p)
		} else {
			s.include = append(s.include, p)
		}
	}
	return s, nil
}

func (s *selection) match(path string) bool {
	if len(s.include) > 0 && !matchAny(s.include, path) {
		return false
	}
	return !matchAny(s.exclude, path)
}

func matchAny(patterns []*pattern, path string) bool {
	for _, p := range patterns {
		if p.match(path) {
			return true
		}
	}
	return false
}
