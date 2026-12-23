// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// The [[GlobalSymbolRegistry]] of an agent record (9.6).

// GlobalSymbol returns the symbol that key has in the registry, and registers a new one if there is none.
func GlobalSymbol(a *Agent, key value.String) *value.Atom {
	k := value.KeyFromString(key)
	sym := a.globalSymbolRegistry[k]
	if sym == nil {
		if a.globalSymbolRegistry == nil {
			a.globalSymbolRegistry = map[value.Key]*value.Atom{}
		}
		sym = value.NewSymbol(key.Value())
		a.globalSymbolRegistry[k] = sym
	}
	return sym
}

// KeyForSymbol returns the string that registered sym, or undefined.
func KeyForSymbol(a *Agent, sym *value.Atom) value.Value {
	key := sym.Description() // The key of a registered symbol is also its description.
	if key.IsString() && a.globalSymbolRegistry[value.KeyFromString(key.Str())] == sym {
		return key
	}
	return value.Undefined()
}
