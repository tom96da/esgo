// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"cmp"
	"context"
	"iter"
	"path"
	"slices"
	"strings"
	"sync"
)

// The ranks in which cases start, by what the cache knows of them.
const (
	rankUnknown = iota
	rankFailed
	rankOther
)

// priority tells what starts first. A lower rank does, and then a longer time.
type priority struct {
	rank int
	ms   float64
}

func (p priority) compare(q priority) int {
	return cmp.Or(cmp.Compare(p.rank, q.rank), cmp.Compare(q.ms, p.ms))
}

// order sorts the folders by the time of all their cases, and the test files in each by their slowest case, so that the
// longest start first, as known from the cache. That keeps a long one from being left alone at the end. What has a case
// that the cache does not know starts before that, and what has a case that failed before starts first among the known.
// The cases of a file and of a folder stay together, so that both complete as the run goes on.
func order(cases []*testCase, cache record) {
	files, folders := map[string]priority{}, map[string]priority{}
	for _, c := range cases {
		p := priority{rank: rankOther}
		switch r := cache[caseID{c.path, c.mode}]; {
		case r == nil:
			p.rank = rankUnknown
		case r.Status.failed():
			p.rank, p.ms = rankFailed, r.MS
		default:
			p.ms = r.MS
		}
		dirPath, file := path.Dir(c.path), p
		if old, ok := files[c.path]; ok {
			file = priority{min(p.rank, old.rank), max(p.ms, old.ms)}
		}
		files[c.path] = file
		if old, ok := folders[dirPath]; ok {
			p = priority{min(p.rank, old.rank), p.ms + old.ms}
		}
		folders[dirPath] = p
	}
	slices.SortStableFunc(cases, func(a, b *testCase) int {
		x, y := path.Dir(a.path), path.Dir(b.path)
		return cmp.Or(folders[x].compare(folders[y]), strings.Compare(x, y),
			files[a.path].compare(files[b.path]), strings.Compare(a.path, b.path))
	})
}

// schedule hands out the cases of a run to the workers of a pool. A worker takes a folder for itself and runs its cases
// in turn. Once every folder has a worker, the workers without one help with those that have the most cases left.
type schedule struct {
	mu      sync.Mutex
	waiting []*folderWork // The folders that no worker has taken, in the order in which they start.
	taken   []*folderWork
}

// folderWork is what is left to run of a folder.
type folderWork struct {
	cases   []*testCase
	workers int
}

// newSchedule takes cases whose folders lie together.
func newSchedule(cases []*testCase) *schedule {
	s := &schedule{}
	dirPath := ""
	for _, c := range cases {
		if d := path.Dir(c.path); d != dirPath || len(s.waiting) == 0 {
			dirPath = d
			s.waiting = append(s.waiting, &folderWork{})
		}
		last := s.waiting[len(s.waiting)-1]
		last.cases = append(last.cases, c)
	}
	return s
}

// worker gives the cases of one worker until none is left or ctx ends.
func (s *schedule) worker(ctx context.Context) iter.Seq[*testCase] {
	return func(yield func(*testCase) bool) {
		own := &folderWork{}
		for ctx.Err() == nil {
			var c *testCase
			if c, own = s.next(own); c == nil || !yield(c) {
				return
			}
		}
	}
}

// next returns the next case of a worker that has the folder own, with the folder it is from, and nil when none is
// left.
func (s *schedule) next(own *folderWork) (*testCase, *folderWork) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(own.cases) == 0 {
		own.workers--
		if own = s.takeFolder(); own == nil {
			return nil, nil
		}
		own.workers++
	}
	c := own.cases[0]
	own.cases = own.cases[1:]
	return c, own
}

func (s *schedule) takeFolder() *folderWork {
	if len(s.waiting) > 0 {
		next := s.waiting[0]
		s.waiting, s.taken = s.waiting[1:], append(s.taken, next)
		return next
	}
	var most *folderWork
	for _, t := range s.taken {
		// Compares the cases left for each worker once this one has joined.
		if len(t.cases) > 0 && (most == nil || len(t.cases)*(most.workers+1) > len(most.cases)*(t.workers+1)) {
			most = t
		}
	}
	return most
}
