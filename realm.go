// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package esgo

import (
	"unsafe"

	"github.com/tom96da/esgo/internal/es"
)

// Realm is a Realm Record of the agent, with its intrinsics and global object.
type Realm struct {
	// Stays the only field for esgo to read the engine's realms as Realms.
	r es.Realm
}

//nolint:gosec // a Realm holds only the engine's realm
func realmOf(r *es.Realm) *Realm { return (*Realm)(unsafe.Pointer(r)) }

func (r *Realm) Global() Value { return Value{r.r.GlobalObject().Value()} }

// HostDefined ties one datum of a host to a realm.
type HostDefined[T any] struct {
	h es.HostDefined[T]
}

// Set replaces the datum of r, also one of another type.
func (h HostDefined[T]) Set(r *Realm, data *T) { h.h.Set(&r.r, data) }

// Of returns the datum of r, and nil when it has none of type T.
func (h HostDefined[T]) Of(r *Realm) *T { return h.h.Of(&r.r) }
