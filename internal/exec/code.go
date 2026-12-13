// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
)

// State is what exec keeps for one agent.
type State struct {
	Codes                      Codes
	moduleAsyncEvaluationCount int // The agent's [[ModuleAsyncEvaluationCount]], initially 0.
}

// IncrementModuleAsyncEvaluationCount increments the count and returns one more than the specification's result,
// which keeps 0 for AsyncEvaluationUnset. Only the order of the results matters.
func (s *State) IncrementModuleAsyncEvaluationCount() int {
	s.moduleAsyncEvaluationCount++
	return s.moduleAsyncEvaluationCount
}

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
