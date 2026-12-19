// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package es

import "github.com/tom96da/esgo/internal/value"

// The [[GlobalSymbolRegistry]] of an agent record (9.6).

// GlobalSymbol returns the symbol that key has in the registry, and registers a new one if there is none.
func GlobalSymbol(c *Agent, key value.String) *value.Atom {
	k := value.KeyFromString(key)
	sym := c.globalSymbolRegistry[k]
	if sym == nil {
		if c.globalSymbolRegistry == nil {
			c.globalSymbolRegistry = map[value.Key]*value.Atom{}
		}
		sym = value.NewSymbol(key.Value())
		c.globalSymbolRegistry[k] = sym
	}
	return sym
}

// KeyForSymbol returns the string that registered sym, or undefined.
func KeyForSymbol(c *Agent, sym *value.Atom) value.Value {
	key := sym.Description() // The key of a registered symbol is also its description.
	if key.IsString() && c.globalSymbolRegistry[value.KeyFromString(key.Str())] == sym {
		return key
	}
	return value.Undefined()
}
