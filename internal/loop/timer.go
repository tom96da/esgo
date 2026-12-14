// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package loop

import (
	"container/heap"
	"time"

	"github.com/tom96da/esgo/internal/es"
)

// minDelay is the shortest delay of a timer.
const minDelay = time.Millisecond

type timer struct {
	at    time.Time
	id    int // Grows with each timer, so it also orders timers with the same time as they were set.
	task  es.Job
	index int
}

type timerHeap []*timer

func (h *timerHeap) Len() int { return len(*h) }

func (h *timerHeap) Less(i, j int) bool {
	a, b := (*h)[i], (*h)[j]
	if a.at.Equal(b.at) {
		return a.id < b.id
	}
	return a.at.Before(b.at)
}

func (h *timerHeap) Swap(i, j int) {
	(*h)[i], (*h)[j] = (*h)[j], (*h)[i]
	(*h)[i].index, (*h)[j].index = i, j
}

func (h *timerHeap) Push(x any) {
	t, _ := x.(*timer)
	t.index = len(*h)
	*h = append(*h, t)
}

func (h *timerHeap) Pop() any {
	old := *h
	t := old[len(old)-1]
	old[len(old)-1] = nil
	*h = old[:len(old)-1]
	return t
}

// first returns the earliest timer, and nil when there is none.
func (h *timerHeap) first() *timer {
	if len(*h) == 0 {
		return nil
	}
	return (*h)[0]
}

// due removes and returns the first timer if its time has come.
func (h *timerHeap) due(now time.Time) *timer {
	if t := h.first(); t != nil && !t.at.After(now) {
		popped, _ := heap.Pop(h).(*timer)
		return popped
	}
	return nil
}

// SetTimer runs task after delay, which is at least one millisecond, and returns the id that ClearTimer takes.
func (l *Loop) SetTimer(delay time.Duration, task es.Job) int {
	l.lastID++
	// A shorter delay counts as 1 ms, so that timers set below 1 ms and at 1 ms run in the order they were set.
	t := &timer{at: time.Now().Add(max(delay, minDelay)), id: l.lastID, task: task}
	heap.Push(&l.timers, t)
	l.timerIDs[t.id] = t
	return t.id
}

// ClearTimer cancels the timer id, which may have run already.
func (l *Loop) ClearTimer(id int) {
	if t := l.timerIDs[id]; t != nil {
		heap.Remove(&l.timers, t.index)
		delete(l.timerIDs, id)
	}
}
