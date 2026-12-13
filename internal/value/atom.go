// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"hash/maphash"
	"sync"
	"sync/atomic"
	"unsafe"
)

// Atom is an interned string or a symbol, so that two atoms are the same key exactly when they are the same pointer.
// Atoms are process-wide and never freed. A symbol keeps its description where an interned string keeps its text.
type Atom struct {
	str             String
	id              uint32
	hash            uint32
	index           uint32
	canonicalNumber float64
	symbol          bool
	hasDesc         bool
	isCanonical     bool
	isIndex         bool
}

// NewSymbol returns a new symbol whose description is desc, which is undefined or a string.
func NewSymbol(desc Value) *Atom {
	a := &Atom{symbol: true, str: emptyString, id: lastSymbolID.Add(1) | symbolIDBit}
	if desc.IsString() {
		a.str, a.hasDesc = desc.Str(), true
	}
	return a
}

func (a *Atom) IsSymbol() bool { return a.symbol }

// Str returns the string of an interned atom, or the description of a symbol as a string.
func (a *Atom) Str() String { return a.str }

// Description returns the description of a symbol, undefined if it has none.
func (a *Atom) Description() Value {
	if !a.hasDesc {
		return Undefined()
	}
	return a.str.Value()
}

// ID returns an integer that no other atom of the process has.
func (a *Atom) ID() uint32 { return a.id }

// CanonicalNumeric returns the number that the string of the atom is the canonical form of, and false if there is
// none.
func (a *Atom) CanonicalNumeric() (float64, bool) { return a.canonicalNumber, a.isCanonical }

const (
	idChunkBits = 12
	idChunkSize = 1 << idChunkBits
	// Symbols take their ids from a counter of their own with this bit set. They stay out of the id table, so that
	// they can be collected and do not stretch the table.
	symbolIDBit = 1 << 31
	// The header of a string keeps the id of its atom at atomWordOffset before the payload, after the hash.
	atomWordOffset = 4
	tableInitial   = 1024
	loadPercent    = 75
	percent        = 100
)

type atomTable struct {
	slots []atomic.Pointer[Atom]
	mask  uint32
}

// The ids resolve to atoms through chunks that are published once and never move, so a reader takes no lock. The
// hash table is replaced as a whole when it grows, under atomMu, which also orders inserts.
//
//nolint:gochecknoglobals // Atoms are process-wide by design, shared by every agent.
var (
	lastAtomID   atomic.Uint32
	lastSymbolID atomic.Uint32
	idTable      atomic.Pointer[[]*idChunk]
	table        atomic.Pointer[atomTable]
	atomMu       sync.Mutex
	atomCount    int
)

type idChunk [idChunkSize]atomic.Pointer[Atom]

// registerID gives an interned string its id and makes the id resolve to it. The caller holds atomMu, which orders
// the growth of the chunk list.
func registerID(atom *Atom) {
	atom.id = lastAtomID.Add(1)
	n := int(atom.id >> idChunkBits)
	chunks := idTable.Load()
	if chunks == nil || n >= len(*chunks) {
		grown := make([]*idChunk, n+1)
		if chunks != nil {
			copy(grown, *chunks)
		}
		for i := range grown {
			if grown[i] == nil {
				grown[i] = new(idChunk)
			}
		}
		chunks = &grown
		idTable.Store(chunks)
	}
	(*chunks)[n][atom.id&(idChunkSize-1)].Store(atom)
}

func atomByID(id uint32) *Atom {
	return (*idTable.Load())[id>>idChunkBits][id&(idChunkSize-1)].Load()
}

// loadTable returns the hash table, creating it on first use, as atoms are made while packages initialize.
func loadTable() *atomTable {
	if t := table.Load(); t != nil {
		return t
	}
	table.CompareAndSwap(nil, &atomTable{slots: make([]atomic.Pointer[Atom], tableInitial), mask: tableInitial - 1})
	return table.Load()
}

// cachedAtom returns the atom recorded in the header of s, and nil if there is none.
func cachedAtom(s String) *Atom {
	if s.w&flagHeader != 0 {
		if id := atomic.LoadUint32((*uint32)(unsafe.Add(s.p, -atomWordOffset))); id != 0 {
			return atomByID(id)
		}
	}
	return nil
}

func cacheAtom(s String, a *Atom) {
	if s.w&flagHeader != 0 {
		atomic.StoreUint32((*uint32)(unsafe.Add(s.p, -atomWordOffset)), a.id)
	}
}

func find(s String, h uint32) *Atom {
	t := loadTable()
	for i := h & t.mask; ; i = (i + 1) & t.mask {
		a := t.slots[i].Load()
		if a == nil || a.hash == h && Equal(a.str, s) {
			return a
		}
	}
}

// Lookup returns the atom of s without creating one, and nil if there is none. A computed-key read uses it, as no
// object has a key that was never interned.
func Lookup(s String) *Atom {
	if a := cachedAtom(s); a != nil {
		return a
	}
	a := find(s, s.Hash())
	if a != nil {
		cacheAtom(s, a)
	}
	return a
}

// InternString returns the atom of s, creating it if needed.
func InternString(s String) *Atom {
	if a := cachedAtom(s); a != nil {
		return a
	}
	h := s.Hash()
	a := find(s, h)
	if a == nil {
		a = insert(s, h)
	}
	cacheAtom(s, a)
	return a
}

// Intern requires a name known to the engine and shorter than MaxLength. An ASCII text that is already interned is
// found without allocating.
func Intern(text string) *Atom {
	if asciiString(text) {
		h := foldHash(maphash.String(hashSeed, text))
		t := loadTable()
		for i := h & t.mask; ; i = (i + 1) & t.mask {
			a := t.slots[i].Load()
			if a == nil {
				break
			}
			if a.hash == h && a.str.isLatin1() && a.str.Len() == len(text) && string(a.str.bytes()) == text {
				return a
			}
		}
	}
	s, _ := FromGo(text)
	return InternString(s)
}

func insert(s String, hash uint32) *Atom {
	atomMu.Lock()
	defer atomMu.Unlock()
	if atom := find(s, hash); atom != nil {
		return atom
	}
	atom := &Atom{str: atomString(s), hash: hash}
	registerID(atom)
	atom.str.w |= flagAtom
	if atom.str.w&flagHeader != 0 && atom.str.Len() > 1 { // Only a fresh copy, which no other goroutine sees yet.
		*(*uint32)(unsafe.Add(atom.str.p, -headerSize)) = hash
		cacheAtom(atom.str, atom)
	}
	atom.canonicalNumber, atom.isCanonical = canonicalNumeric(atom.str)
	atom.index, atom.isIndex = arrayIndex(atom.str)
	t := loadTable()
	if (atomCount+1)*percent > len(t.slots)*loadPercent {
		t = grow(t)
	}
	i := hash & t.mask
	for t.slots[i].Load() != nil {
		i = (i + 1) & t.mask
	}
	t.slots[i].Store(atom)
	atomCount++
	return atom
}

func grow(t *atomTable) *atomTable {
	n := growthFactor * len(t.slots)
	grown := &atomTable{slots: make([]atomic.Pointer[Atom], n), mask: uint32((n - 1) & maxUint32)}
	for i := range t.slots {
		if a := t.slots[i].Load(); a != nil {
			j := a.hash & grown.mask
			for grown.slots[j].Load() != nil {
				j = (j + 1) & grown.mask
			}
			grown.slots[j].Store(a)
		}
	}
	table.Store(grown)
	return grown
}

// atomString returns a flat copy of s in its canonical form with a header. The empty string and the one-unit
// Latin-1 strings are already shared and are returned as they are.
func atomString(s String) String {
	s = s.flat()
	n := s.Len()
	switch {
	case n == 0:
		return emptyString
	case n == 1 && s.unit(0) < latin1Units:
		return unitStrings[s.unit(0)]
	case s.isLatin1():
		a, d := allocLatin1(n)
		copy(d, s.bytes())
		if isASCII(d) {
			a.w |= flagASCII
		}
		return a
	}
	a, _ := FromUTF16(s.units())
	return a
}

type WellKnown uint8

const (
	SymbolAsyncDispose WellKnown = iota
	SymbolAsyncIterator
	SymbolDispose
	SymbolHasInstance
	SymbolIsConcatSpreadable
	SymbolIterator
	SymbolMatch
	SymbolMatchAll
	SymbolReplace
	SymbolSearch
	SymbolSpecies
	SymbolSplit
	SymbolToPrimitive
	SymbolToStringTag
	SymbolUnscopables
	wellKnownCount
)

//nolint:gochecknoglobals // The well-known symbols are shared by all realms, as the specification requires.
var wellKnown = makeWellKnown()

func makeWellKnown() *[wellKnownCount]*Atom {
	names := [wellKnownCount]string{
		"asyncDispose", "asyncIterator", "dispose", "hasInstance", "isConcatSpreadable", "iterator", "match",
		"matchAll", "replace", "search", "species", "split", "toPrimitive", "toStringTag", "unscopables",
	}
	var t [wellKnownCount]*Atom
	for i, name := range names {
		desc, _ := FromGo("Symbol." + name)
		t[i] = NewSymbol(desc.Value())
	}
	return &t
}

func (w WellKnown) Symbol() *Atom { return wellKnown[w] }
