// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package value

import (
	"hash/maphash"
	"slices"
	"sync"
	"sync/atomic"
	"unsafe"
	"weak"
)

// Atom is an interned string or a symbol, so that two atoms are the same key exactly when they are the same pointer.
// Atoms are process-wide, and an interned string is freed once nothing refers to it, as the table holds it weakly. A
// string interned again later gets a new atom. A symbol keeps its description where an interned string keeps its
// text.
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

// symbolAtom is the Atom of a symbol. Its Atom comes first, so that the symbol is found from it.
type symbolAtom struct {
	Atom

	weak *WeakEntries
}

// NewSymbol returns a new symbol whose description is desc, which is undefined or a string.
func NewSymbol(desc Value) *Atom {
	a := &symbolAtom{Atom: Atom{symbol: true, str: emptyString, id: lastSymbolID.Add(1) | symbolIDBit}}
	if desc.IsString() {
		a.str, a.hasDesc = desc.Str(), true
	}
	return &a.Atom
}

func (atom *Atom) IsSymbol() bool { return atom.symbol }

func (atom *Atom) IsWellKnown() bool { return slices.Contains(wellKnown[:], atom) }

// Str returns the string of an interned atom, or the description of a symbol as a string.
func (atom *Atom) Str() String { return atom.str }

// Description returns the description of a symbol, undefined if it has none.
func (atom *Atom) Description() Value {
	if !atom.hasDesc {
		return Undefined()
	}
	return atom.str.Value()
}

// WeakEntries returns the entries of weak collections whose key is the symbol atom, which must not be well-known, as
// agents share those. They are nil when there are none, unless create is set.
func (atom *Atom) WeakEntries(create bool) *WeakEntries {
	symbol := (*symbolAtom)(unsafe.Pointer(atom))
	if symbol.weak == nil && create {
		symbol.weak = &WeakEntries{}
	}
	return symbol.weak
}

// ID returns an integer that no other live atom of the process has. The id of a freed atom is given again.
func (atom *Atom) ID() uint32 { return atom.id }

// CanonicalNumeric returns the number that the string of the atom is the canonical form of, and false if there is
// none.
func (atom *Atom) CanonicalNumeric() (float64, bool) { return atom.canonicalNumber, atom.isCanonical }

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

// atomEntry is the place of an interned string in the hash table and the id table. It holds the atom weakly, so that
// the tables keep no atom alive.
type atomEntry struct {
	atom weak.Pointer[Atom]
	hash uint32
	id   uint32
}

type atomTable struct {
	slots []atomic.Pointer[atomEntry]
	mask  uint32
}

// The ids resolve to entries through chunks that are published once and never move, so a reader takes no lock. The
// hash table is replaced as a whole when it fills, under atomMu, which also orders inserts. A freed atom's entry
// stays until then, skipped by searches, and the rebuild drops it and gives its id to freeIDs, which costs nothing
// per atom when it is freed.
//
//nolint:gochecknoglobals // atoms are process-wide by design, shared by every agent
var (
	lastAtomID   atomic.Uint32
	lastSymbolID atomic.Uint32
	idTable      atomic.Pointer[[]*idChunk]
	table        atomic.Pointer[atomTable]
	atomMu       sync.Mutex
	atomCount    int // The entries in the hash table, of live and freed atoms.
	freeIDs      []uint32
)

type idChunk [idChunkSize]atomic.Pointer[atomEntry]

// registerID gives an interned string an id and makes the id resolve to its entry. The caller holds atomMu, which
// orders the growth of the chunk list.
func registerID(entry *atomEntry) {
	if n := len(freeIDs); n > 0 {
		entry.id, freeIDs = freeIDs[n-1], freeIDs[:n-1]
	} else {
		entry.id = lastAtomID.Add(1)
	}
	n := int(entry.id >> idChunkBits)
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
	(*chunks)[n][entry.id&(idChunkSize-1)].Store(entry)
}

// atomByID returns the live atom with the id, and nil if there is none.
func atomByID(id uint32) *Atom {
	if e := (*idTable.Load())[id>>idChunkBits][id&(idChunkSize-1)].Load(); e != nil {
		return e.atom.Value()
	}
	return nil
}

// loadTable returns the hash table, creating it on first use, as atoms are made while packages initialize.
func loadTable() *atomTable {
	if t := table.Load(); t != nil {
		return t
	}
	table.CompareAndSwap(nil, &atomTable{slots: make([]atomic.Pointer[atomEntry], tableInitial), mask: tableInitial - 1})
	return table.Load()
}

// cachedAtom returns the atom recorded in the header of s, and nil if there is none. The id may have been given to
// another atom since s recorded it, so the atom counts only if its string is s or equal to it.
func cachedAtom(s String) *Atom {
	if s.w&flagHeader != 0 {
		if id := atomic.LoadUint32((*uint32)(unsafe.Add(s.p, -atomWordOffset))); id != 0 {
			if a := atomByID(id); a != nil && (a.str.p == s.p || Equal(a.str, s)) {
				return a
			}
		}
	}
	return nil
}

func cacheAtom(s String, atom *Atom) {
	if s.w&flagHeader != 0 {
		atomic.StoreUint32((*uint32)(unsafe.Add(s.p, -atomWordOffset)), atom.id)
	}
}

func find(s String, h uint32) *Atom {
	t := loadTable()
	for i := h & t.mask; ; i = (i + 1) & t.mask {
		e := t.slots[i].Load()
		if e == nil {
			return nil
		}
		if e.hash == h {
			if a := e.atom.Value(); a != nil && Equal(a.str, s) {
				return a
			}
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
			e := t.slots[i].Load()
			if e == nil {
				break
			}
			if e.hash != h {
				continue
			}
			if a := e.atom.Value(); a != nil && a.str.isLatin1() && a.str.Len() == len(text) &&
				string(a.str.bytes()) == text {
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
	entry := &atomEntry{atom: weak.Make(atom), hash: hash}
	registerID(entry)
	atom.id = entry.id
	if atom.str.w&flagHeader != 0 && atom.str.Len() > 1 { // Only a fresh copy, which no other goroutine sees yet.
		*(*uint32)(unsafe.Add(atom.str.p, -headerSize)) = hash
		cacheAtom(atom.str, atom)
	}
	atom.canonicalNumber, atom.isCanonical = canonicalNumeric(atom.str)
	atom.index, atom.isIndex = arrayIndex(atom.str)
	t := loadTable()
	if (atomCount+1)*percent > len(t.slots)*loadPercent {
		t = rebuild(t)
	}
	i := hash & t.mask
	for t.slots[i].Load() != nil {
		i = (i + 1) & t.mask
	}
	t.slots[i].Store(entry)
	atomCount++
	return atom
}

// rebuild replaces the hash table by one that holds only the entries of live atoms, and frees the ids of the others.
// The new table is twice as large unless at least half of the entries were of freed atoms.
func rebuild(t *atomTable) *atomTable {
	var live []*atomEntry
	chunks := *idTable.Load()
	for i := range t.slots {
		e := t.slots[i].Load()
		switch {
		case e == nil:
		case e.atom.Value() != nil:
			live = append(live, e)
		default:
			chunks[e.id>>idChunkBits][e.id&(idChunkSize-1)].Store(nil)
			freeIDs = append(freeIDs, e.id)
		}
	}
	n := len(t.slots)
	if len(live)*2 > atomCount {
		n *= growthFactor
	}
	grown := &atomTable{slots: make([]atomic.Pointer[atomEntry], n), mask: uint32((n - 1) & maxUint32)}
	for _, e := range live {
		j := e.hash & grown.mask
		for grown.slots[j].Load() != nil {
			j = (j + 1) & grown.mask
		}
		grown.slots[j].Store(e)
	}
	atomCount = len(live)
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
	SymbolAsyncDispose WellKnown = iota + 1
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

//nolint:gochecknoglobals // the well-known symbols are shared by all realms, as the specification requires
var wellKnown = makeWellKnown()

func makeWellKnown() *[wellKnownCount]*Atom {
	names := [wellKnownCount]string{
		"", "asyncDispose", "asyncIterator", "dispose", "hasInstance", "isConcatSpreadable", "iterator", "match",
		"matchAll", "replace", "search", "species", "split", "toPrimitive", "toStringTag", "unscopables",
	}
	var t [wellKnownCount]*Atom
	for i, name := range names[SymbolAsyncDispose:] {
		desc, _ := FromGo("Symbol." + name)
		t[SymbolAsyncDispose+WellKnown(i)] = NewSymbol(desc.Value())
	}
	return &t
}

func (w WellKnown) Symbol() *Atom { return wellKnown[w] }
