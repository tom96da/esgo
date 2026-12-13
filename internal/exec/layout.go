// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Package exec holds the contract that the interpreter, compiled code and the loader share.
package exec

import "github.com/tom96da/esgo/internal/ir"

// Layout is the frame of an IR function, which the interpreter and the compiled tier lay out the same way. A slot is
// the index of its local, and -1 marks an absent one.
type Layout struct {
	Slots   int
	Boxed   []bool // A boxed slot holds the cell of its local as an internal marker.
	Params  []int
	Rest    int
	Special Specials
}

// Specials holds the slots of the special bindings of a function.
type Specials struct {
	This, NewTarget, Home, Arguments, Self, EvalVars, Completion int
}

func LayoutOf(function *ir.Function) *Layout {
	layout := &Layout{Slots: len(function.Locals), Boxed: make([]bool, len(function.Locals)), Rest: slotOf(function.Rest)}
	for i, local := range function.Locals {
		layout.Boxed[i] = local.Boxed
	}
	layout.Params = make([]int, len(function.Params))
	for i, p := range function.Params {
		layout.Params[i] = p.Index
	}
	layout.Special = Specials{
		This: slotOf(function.This), NewTarget: slotOf(function.NewTarget), Home: slotOf(function.Home),
		Arguments: slotOf(function.Arguments), Self: slotOf(function.Self), EvalVars: slotOf(function.EvalVars),
		Completion: slotOf(function.Completion),
	}
	return layout
}

func slotOf(local *ir.Local) int {
	if local == nil {
		return -1
	}
	return local.Index
}
