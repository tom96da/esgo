// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import (
	"runtime"
	"slices"
	"time"
	"weak"

	"github.com/tom96da/esgo/internal/value"
)

// weakRounds moves the values of weak collections between the keys and the collections, so that Go frees those that the
// program cannot reach. A value that is with its key goes with the key, and one that is with its collection goes with
// the collection, also when the two refer to each other. In the first half of a round the values of the collections
// that were not used for a while are with the collections, and in the second half all are with their keys. A value that
// the program can reach is never lost, as it can reach both the key and the collection.
//
// A half lasts until a full garbage collection is over. A value can stay when it would go only with the values of an
// unreachable collection on one side and those of a reachable one that is never used on the other.
type weakRounds struct {
	round   int
	first   bool // Whether this is the first half of the round.
	running bool // Whether the next half is due after a garbage collection.
	members []weakMember

	// Where the half goes on, as it moves the values in steps.
	next   int // The next member.
	from   int // The index of the next key of that member.
	packed int // The index that the next key gets in the second half, which leaves out the keys that were freed.
	kept   int // The members before next that were not freed.
}

type weakMember struct {
	data weak.Pointer[WeakCollection]
	keys *value.WeakKeys
}

// weakStep is how many keys a step goes over. Keeps a large collection from pausing the program for long.
const weakStep = 10000

// add makes data, which gets its first key, a member.
func (rounds *weakRounds) add(c *Agent, data *WeakCollection) {
	rounds.members = append(rounds.members, weakMember{data: weak.Make(data), keys: data.keys})
	if !rounds.running {
		rounds.running = true
		startHalfAfterGC(c)
	}
}

// probe is an object that nothing refers to. Its pointer keeps Go from placing it in one block with other objects,
// which could keep its cleanup from running.
type probe struct{ _ *probe }

// startHalfAfterGC starts the next half of a round after a full garbage collection that begins after the call.
func startHalfAfterGC(c *Agent) {
	// Keeps the cleanup from holding the agent, which would then never be freed.
	runtime.AddCleanup(&probe{}, func(agent weak.Pointer[Agent]) {
		if c := agent.Value(); c != nil {
			c.RequestSafepoint(startWeakHalf)
		}
	}, weak.Make(c))
}

func startWeakHalf(c *Agent) {
	rounds := &c.weakRounds
	rounds.first = !rounds.first
	if rounds.first {
		rounds.round++
	}
	rounds.next, rounds.from, rounds.packed, rounds.kept = 0, 0, 0, 0
	stepWeakHalf(c)
}

// stepWeakHalf goes over as many keys as a step may, and leaves the others to the next step.
func stepWeakHalf(c *Agent) {
	rounds := &c.weakRounds
	for left := weakStep; rounds.next < len(rounds.members); {
		if left <= 0 {
			agent := weak.Make(c)
			time.AfterFunc(time.Millisecond, func() { // Lets the program run between two steps.
				if c := agent.Value(); c != nil {
					c.RequestSafepoint(stepWeakHalf)
				}
			})
			return
		}
		left -= rounds.visit(rounds.members[rounds.next], left)
	}
	rounds.members = rounds.members[:rounds.kept]
	if rounds.kept < cap(rounds.members)/4 {
		rounds.members = slices.Clone(rounds.members) // Keeps a list that once was long from staying.
	}
	if rounds.running = rounds.kept > 0; rounds.running {
		startHalfAfterGC(c)
	}
}

// visit goes over at most n keys of member, which is the next one, and makes the one after it the next when those were
// the last. It returns how many keys those were and one more, as there may be many members without keys to go over.
func (rounds *weakRounds) visit(member weakMember, n int) int {
	data := member.data.Value()
	if data == nil {
		n = member.keys.Drop(n)
		if member.keys.Len() == 0 {
			rounds.advance()
		}
		return n + 1
	}
	if rounds.first && rounds.from == 0 {
		rounds.choose(data)
	}
	from, end := rounds.from, rounds.end(data)
	rounds.from = min(from+n, end)
	for i := from; i < rounds.from; i++ {
		if rounds.first {
			data.hold(i)
		} else {
			rounds.packed = data.giveBack(i, rounds.packed)
		}
	}
	n = rounds.from - from
	if rounds.from == end {
		if !rounds.first && data.held != nil {
			data.keys.Truncate(rounds.packed)
			data.held = nil
		}
		rounds.advance()
		rounds.members[rounds.kept] = member
		rounds.kept++
	}
	return n + 1
}

// choose decides at the start of a round whether the values of data move and whether its keys are packed.
func (rounds *weakRounds) choose(data *WeakCollection) {
	idle := rounds.isIdle(data)
	switch {
	case idle && data.refers:
		data.held = make([]value.Value, data.keys.Len())
	case idle || data.keys.MostlyFreed():
		data.held = []value.Value{} // No value moves, but the second half packs the keys.
	}
}

// end returns the index after the last key of data that this half goes over.
func (rounds *weakRounds) end(data *WeakCollection) int {
	if rounds.first || data.held == nil {
		return len(data.held)
	}
	return data.keys.Len()
}

// advance takes the next member out of its place and goes on to the one after it.
func (rounds *weakRounds) advance() {
	rounds.members[rounds.next] = weakMember{}
	rounds.next++
	rounds.from, rounds.packed = 0, 0
}

// isIdle reports whether the program has not used data for a number of whole rounds. The number is 1 in every second
// round, 2 in every fourth, and so on, as a program may use a collection however seldom.
func (rounds *weakRounds) isIdle(data *WeakCollection) bool {
	return rounds.round-data.used > rounds.round&-rounds.round
}

// hold moves the value of the key at the index i to the collection. Only objects and symbols move, as other values
// refer to nothing.
func (data *WeakCollection) hold(i int) {
	if entry := data.keys.Entry(i); entry != nil && (entry.V.IsObject() || entry.V.IsSymbol()) {
		data.held[i], entry.V = entry.V, value.Uninitialized()
	}
}

// giveBack moves the value of the key at the index i back to it, and the key to the index kept. It returns the index
// for the next key.
func (data *WeakCollection) giveBack(i, kept int) int {
	entry, kept := data.keys.Pack(i, kept)
	if i < len(data.held) && !data.held[i].IsNumber() {
		if entry != nil {
			entry.V = data.held[i]
		}
		data.held[i] = value.Value{}
	}
	return kept
}
