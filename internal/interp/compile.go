// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

// compiler compiles the code of one function.
type compiler struct {
	in   *Interp
	fn   *function
	src  *ir.Function
	unit *unit
	// Statements that suspend compile to resumable closures while resumable is set.
	resumable bool
	// The nesting of the closure being compiled, and the deepest nesting of the function's body.
	depth, maxDepth int
}

// nestingPerWeight is how many levels of nested closures in a function's body add one to the weight of its calls.
// It keeps the Go stack of calls up to the default depth limit, with an eval of code nested to the parser's limit on
// top, within half of the largest stack that Go grows to.
const nestingPerWeight = 32

func (cp *compiler) nest() {
	cp.depth++
	cp.maxDepth = max(cp.maxDepth, cp.depth)
}

func (cp *compiler) unnest() { cp.depth-- }

func (fn *function) compile() {
	src := fn.src
	fn.compiled = true
	fn.layout = *exec.LayoutOf(src)
	if src.MappedArguments {
		fn.mapped = make([]int, len(src.Params))
		for i, p := range src.Params {
			fn.mapped[i] = -1
			if p.Kind == ir.LocalParam {
				fn.mapped[i] = p.Index
			}
		}
	}
	cp := &compiler{in: fn.in, fn: fn, src: src, unit: fn.unit}
	fn.paramScope = cp.scope(src.ParamScope)
	if len(src.ParamInit) > 0 {
		fn.paramInit = cp.stmts(src.ParamInit)
	}
	fn.resumable = src.Generator || src.Async
	cp.resumable = fn.resumable
	fn.body = cp.block(src.Body)
	fn.weight = 1 + cp.maxDepth/nestingPerWeight
}

// initKind is how entering a scope initializes a local.
type initKind uint8

const (
	initUndefined initKind = iota
	initUninitialized
	initPrivateName
	initEvalVars
)

type slotInit struct {
	slot  int
	boxed bool
	kind  initKind
	desc  value.String // The description of a private name.
}

type funcInit struct {
	fn    *ir.Function
	name  value.Value
	write func(frm *frame, v value.Value)
}

// scopeEntry is what entering a scope does, as BlockDeclarationInstantiation and its kin do.
type scopeEntry struct {
	inits []slotInit
	funcs []funcInit
}

func (cp *compiler) scope(s *ir.Scope) scopeEntry {
	var entry scopeEntry
	if s == nil {
		return entry
	}
	for _, l := range s.Locals {
		init := slotInit{slot: l.Index, boxed: l.Boxed}
		switch {
		case l.Kind == ir.LocalPrivateName:
			init.kind = initPrivateName
			init.desc, _ = value.FromWTF8(l.Name)
		case l.Kind == ir.LocalEvalVars:
			init.kind = initEvalVars
		case l.Uninit:
			init.kind = initUninitialized
		}
		entry.inits = append(entry.inits, init)
	}
	for _, f := range s.Funcs {
		init := funcInit{fn: f.Fn, name: nameValue(f.Fn.Name), write: cp.binding(f.Target).initializeBinding}
		entry.funcs = append(entry.funcs, init)
	}
	return entry
}

func (e *scopeEntry) empty() bool { return len(e.inits) == 0 && len(e.funcs) == 0 }

func (e *scopeEntry) enter(frm *frame) {
	e.enterLocals(frm)
	e.enterFuncs(frm)
}

func (e *scopeEntry) enterLocals(frm *frame) {
	for i := range e.inits {
		init := &e.inits[i]
		var val value.Value
		switch init.kind {
		case initUndefined:
			val = value.Undefined()
		case initUninitialized:
			val = value.Uninitialized()
		case initPrivateName:
			val = (&es.PrivateName{Description: init.desc}).Value()
		case initEvalVars:
			val = es.OrdinaryObjectCreate(frm.agent, nil).Value()
		}
		if init.boxed {
			val = (&es.Cell{V: val}).Value()
		}
		frm.slots[init.slot] = val
	}
}

func (e *scopeEntry) enterFuncs(frm *frame) {
	for _, f := range e.funcs {
		fobj := frm.closure(f.fn, nil)
		exec.FinishFunction(frm.agent, fobj, f.fn, f.name, "")
		f.write(frm, fobj.Value())
	}
}

// closure creates the function object of src as a closure of the running code, with the home object home.
func (frm *frame) closure(src *ir.Function, home *es.Object) *es.Function {
	return frm.closureWithPrototype(src, frm.agent.Realm().Intrinsic(exec.FunctionPrototype(src)), home)
}

// closureWithPrototype creates the function object of src as a closure of the running code, with the prototype proto
// and the home object home.
func (frm *frame) closureWithPrototype(src *ir.Function, proto, home *es.Object) *es.Function {
	a := frm.agent
	fobj := es.NewFunction(a, proto, frm.fn.unit.codes.Of(src), a.Realm())
	if len(src.Captures) > 0 {
		fobj.Captures = make([]*es.Cell, len(src.Captures))
		for i, capture := range src.Captures {
			fobj.Captures[i] = frm.capture(capture.From)
		}
	}
	fobj.HomeObject = home
	es.SetFunctionLength(a, &fobj.Object, float64(src.Length))
	return fobj
}

// capture returns the cell that the reference from denotes in the running code.
func (frm *frame) capture(from ir.Ref) *es.Cell {
	if from.Kind == ir.RefCapture {
		return frm.caps[from.Index]
	}
	return es.CellOf(frm.slots[from.Local.Index])
}

// nameValue returns a static function name as a string value.
func nameValue(name string) value.Value {
	s, _ := value.FromWTF8(name)
	return s.Value()
}
