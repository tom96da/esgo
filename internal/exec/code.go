// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
)

// Codes holds the code slots of one agent, one per IR function, which every closure of the function shares.
type Codes struct {
	slots map[*ir.Function]*es.Code
	// Stub fills a new code slot with its first entries, which compile the function on its first call and replace
	// themselves. The running tier sets it.
	Stub func(fn *ir.Function, code *es.Code)
}

// Of returns the code slot of function, creating it on first need.
func (t *Codes) Of(function *ir.Function) *es.Code {
	if code := t.slots[function]; code != nil {
		return code
	}
	if t.slots == nil {
		t.slots = map[*ir.Function]*es.Code{}
	}
	code := &es.Code{}
	t.Stub(function, code)
	t.slots[function] = code
	return code
}
