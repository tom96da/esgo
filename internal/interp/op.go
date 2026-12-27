// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package interp

import (
	"sync"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

type opCompiler func(cp *compiler, call *ir.OpCall) expr

type unaryFunc func(a *es.Agent, v value.Value) value.Value

// opTable holds the compilers of the operations, built on first use, as they refer back to the compiler.
//
//nolint:gochecknoglobals // a table that nothing writes to
var opTable struct {
	once      sync.Once
	compilers map[ir.Op]opCompiler
}

func opCompilers() map[ir.Op]opCompiler {
	opTable.once.Do(func() { opTable.compilers = makeOpCompilers() })
	return opTable.compilers
}

//nolint:funlen // a table split in parts would no longer show one entry for every IR operation
func makeOpCompilers() map[ir.Op]opCompiler {
	return map[ir.Op]opCompiler{
		ir.OpMakeReference: compileMakeReference,
		ir.OpGetValue: internalOf(func(frm *frame, x *reference, _ []value.Value) value.Value {
			return x.getValue(frm)
		}),
		ir.OpPutValue: internalOf(func(frm *frame, x *reference, args []value.Value) value.Value {
			x.putValue(frm, args[0])
			return value.Undefined()
		}),
		ir.OpToString: unaryOp(func(a *es.Agent, v value.Value) value.Value { return es.ToString(a, v).Value() }),
		ir.OpToObject: namedOp(func(a *es.Agent, v value.Value, name string) value.Value {
			return es.ToObject(a, es.RequireObjectCoercible(a, v, name, ""), "").Value()
		}),
		ir.OpToPropertyKey: unaryOp(func(a *es.Agent, v value.Value) value.Value {
			return es.ToPropertyKey(a, v).Value()
		}),
		ir.OpRequireObjectCoercible: namedOp(func(a *es.Agent, v value.Value, name string) value.Value {
			return es.RequireObjectCoercible(a, v, name, "")
		}),
		ir.OpCopyDataProperties: compileCopyDataProperties,
		ir.OpPrivateFieldAdd:    compilePrivateFieldAdd,
		ir.OpDefineField: valueOp(func(a *es.Agent, args []value.Value) value.Value {
			es.CreateDataPropertyOrThrow(a, es.ObjectOf(args[0]), es.ToPropertyKey(a, args[1]), args[2])
			return value.Undefined()
		}),
		ir.OpIteratorObject: internalOf(func(_ *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			return x.Iterator.Value()
		}),
		ir.OpIteratorDone: internalOf(func(_ *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			return value.Bool(x.Done)
		}),
		ir.OpGetAsyncIterator: namedOp(func(a *es.Agent, v value.Value, name string) value.Value {
			return internal(es.GetIterator(a, v, es.IteratorAsync, name, ""))
		}),
		ir.OpGetIterator: namedOp(func(a *es.Agent, v value.Value, name string) value.Value {
			return internal(es.GetIterator(a, v, es.IteratorSync, name, ""))
		}),
		ir.OpIteratorCallNext: internalOf(iteratorCallNext),
		ir.OpIteratorComplete: unaryOp(func(a *es.Agent, v value.Value) value.Value {
			return value.Bool(es.IteratorComplete(a, es.CheckIteratorResult(a, v)))
		}),
		ir.OpIteratorValue: unaryOp(func(a *es.Agent, v value.Value) value.Value {
			return es.IteratorValue(a, es.CheckIteratorResult(a, v))
		}),
		ir.OpIteratorStepValue: internalOf(func(frm *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			v, _ := es.IteratorStepValue(frm.agent, x)
			return v
		}),
		ir.OpCheckObject: unaryOp(func(a *es.Agent, v value.Value) value.Value {
			es.CheckReturnResult(a, v)
			return v
		}),
		ir.OpIteratorClose: internalOf(func(frm *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			es.IteratorClose(frm.agent, x)
			return value.Undefined()
		}),
		ir.OpIteratorCloseOnThrow: internalOf(func(frm *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			es.IteratorCloseOnThrow(frm.agent, x)
			return value.Undefined()
		}),
		ir.OpIteratorReturnMethod: internalOf(func(frm *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			return es.GetMethod(frm.agent, x.Iterator.Value(), keyReturn, "", "", nil)
		}),
		ir.OpIteratorToList: internalOf(func(frm *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			return internal(es.IteratorToList(frm.agent, x))
		}),
		ir.OpAddDisposableResource: compileAddDisposableResource,
		ir.OpDisposeCall: internalOf(func(frm *frame, x *es.DisposableResource, _ []value.Value) value.Value {
			return x.Dispose(frm.agent)
		}),
		ir.OpDisposeHasMethod: internalOf(func(_ *frame, x *es.DisposableResource, _ []value.Value) value.Value {
			return value.Bool(x.HasDisposeMethod())
		}),
		ir.OpDisposeIsAsync: internalOf(func(_ *frame, x *es.DisposableResource, _ []value.Value) value.Value {
			return value.Bool(x.Kind == es.AsyncDispose)
		}),
		ir.OpDisposeNext: internalOf(disposeNext),
		ir.OpDisposeResources: internalOf(func(frm *frame, x *es.DisposableResourceStack, args []value.Value) value.Value {
			x.DisposeResources(frm.agent, es.ToBoolean(args[0]), args[1])
			return value.Undefined()
		}),
		ir.OpSuppressError: valueOp(func(a *es.Agent, args []value.Value) value.Value {
			return es.SuppressError(a, es.ToBoolean(args[0]), args[1], args[2])
		}),
		ir.OpIteratorToArray: internalOf(func(frm *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			var list []value.Value
			if !x.Done {
				list = es.IteratorToList(frm.agent, x)
			}
			return es.CreateArrayFromList(frm.agent, list).Value()
		}),
		ir.OpNewDisposableResourceStack: func(*compiler, *ir.OpCall) expr {
			return func(*frame) value.Value { return internal(&es.DisposableResourceStack{}) }
		},
		ir.OpSetFunctionName:               compileSetFunctionName,
		ir.OpCreateUnmappedArgumentsObject: compileCreateUnmappedArgumentsObject,
		ir.OpGetTemplateObject:             compileGetTemplateObject,
		ir.OpSubstitutionTemplate:          compileSubstitutionTemplate,
		ir.OpCallThisValue: internalOf(func(_ *frame, x *reference, _ []value.Value) value.Value {
			return x.thisValue()
		}),
		ir.OpGetSuperConstructor: unaryOp(es.GetSuperConstructor),
		ir.OpIsUndefinedOrNull: unaryOp(func(_ *es.Agent, v value.Value) value.Value {
			return value.Bool(v.IsNullish())
		}),
		ir.OpImportCall: compileImportCall,
		ir.OpImportMeta: compileImportMeta,
		ir.OpPrivateIn:  compilePrivateIn,
		ir.OpForInNext: internalOf(func(frm *frame, x *es.ForInIterator, _ []value.Value) value.Value {
			return x.Next(frm.agent)
		}),
		ir.OpForInStart: unaryOp(forInStart),
		ir.OpDebugger:   compileDebugger,
		ir.OpClassHeritage: namedOp(func(a *es.Agent, v value.Value, name string) value.Value {
			return internal(classHeritage(a, v, name))
		}),
		ir.OpAnnexBDefinable: compileAnnexBDefinable,
		ir.OpRegExpCreate:    compileRegExpCreate,
		ir.OpThrowError:      compileThrowError,
	}
}

func (cp *compiler) opCall(call *ir.OpCall) expr { return opCompilers()[call.Op](cp, call) }

// internal holds a record of the engine as a value.
func internal(x any) value.Value { return (&es.Internal{V: x}).Value() }

func unaryOp(f unaryFunc) opCompiler {
	return func(cp *compiler, call *ir.OpCall) expr {
		arg := cp.expr(call.Args[0])
		return func(frm *frame) value.Value { return f(frm.agent, arg(frm)) }
	}
}

// namedOp compiles an operation of one argument that a message names by the source name of the call.
func namedOp(f func(a *es.Agent, v value.Value, name string) value.Value) opCompiler {
	return func(cp *compiler, call *ir.OpCall) expr {
		arg, name := cp.expr(call.Args[0]), call.SourceName
		return func(frm *frame) value.Value { return f(frm.agent, arg(frm), name) }
	}
}

// valueOp compiles an operation that takes its arguments as values in order.
func valueOp(f func(a *es.Agent, args []value.Value) value.Value) opCompiler {
	return func(cp *compiler, call *ir.OpCall) expr {
		args := cp.exprs(call.Args)
		return func(frm *frame) value.Value {
			vals := make([]value.Value, len(args))
			for i, arg := range args {
				vals[i] = arg(frm)
			}
			return f(frm.agent, vals)
		}
	}
}

// internalOf compiles an operation whose first argument is a temporary holding an internal record of type T, and
// whose other arguments are values.
func internalOf[T any](run func(frm *frame, x T, args []value.Value) value.Value) opCompiler {
	return func(cp *compiler, call *ir.OpCall) expr {
		first := cp.expr(call.Args[0])
		rest := cp.exprs(call.Args[1:])
		return func(frm *frame) value.Value {
			x, _ := es.InternalOf(first(frm)).V.(T)
			vals := make([]value.Value, len(rest))
			for i, arg := range rest {
				vals[i] = arg(frm)
			}
			return run(frm, x, vals)
		}
	}
}

func (cp *compiler) exprs(list []ir.Expr) []expr {
	out := make([]expr, len(list))
	for i, e := range list {
		out[i] = cp.expr(e)
	}
	return out
}

func compileMakeReference(cp *compiler, call *ir.OpCall) expr {
	ref := cp.reference(call.Args[0])
	return func(frm *frame) value.Value { return internalReference(ref(frm)) }
}

func compileCopyDataProperties(cp *compiler, call *ir.OpCall) expr {
	args := cp.exprs(call.Args)
	return func(frm *frame) value.Value {
		target := args[0](frm)
		source := args[1](frm)
		excluded := make([]value.Key, len(args)-firstExcluded)
		for i, arg := range args[firstExcluded:] {
			excluded[i] = es.ToPropertyKey(frm.agent, arg(frm))
		}
		es.CopyDataProperties(frm.agent, es.ObjectOf(target), source, excluded)
		return target
	}
}

func compilePrivateFieldAdd(cp *compiler, call *ir.OpCall) expr {
	obj, name, v := cp.expr(call.Args[0]), cp.binding(identRef(call.Args[1])), cp.expr(call.Args[2])
	return func(frm *frame) value.Value {
		o := obj(frm)
		pn := es.PrivateNameOf(name.read(frm))
		es.PrivateFieldAdd(frm.agent, es.ObjectOf(o), pn, v(frm))
		return value.Undefined()
	}
}

func iteratorCallNext(frm *frame, rec *es.IteratorRecord, args []value.Value) value.Value {
	return es.Call(frm.agent, rec.NextMethod, rec.Iterator.Value(), args...)
}

func compileAddDisposableResource(cp *compiler, call *ir.OpCall) expr {
	stack, v, name := cp.expr(call.Args[0]), cp.expr(call.Args[1]), call.SourceName
	kind := es.SyncDispose
	if litString(call.Args[2]) == "async-dispose" {
		kind = es.AsyncDispose
	}
	return func(frm *frame) value.Value {
		dc, _ := es.InternalOf(stack(frm)).V.(*es.DisposableResourceStack)
		dc.AddDisposableResource(frm.agent, v(frm), kind, name)
		return value.Undefined()
	}
}

// disposeNext gives the last resource, removed from the scope, and undefined when none is left.
func disposeNext(_ *frame, dc *es.DisposableResourceStack, _ []value.Value) value.Value {
	if r := dc.Pop(); r != nil {
		return internal(r)
	}
	return value.Undefined()
}

func compileSetFunctionName(cp *compiler, call *ir.OpCall) expr {
	f, key := cp.expr(call.Args[0]), cp.expr(call.Args[1])
	prefix := ""
	if len(call.Args) > prefixArg {
		prefix = litString(call.Args[prefixArg])
	}
	return func(frm *frame) value.Value {
		fv := f(frm)
		k := key(frm)
		if k.IsInternal() {
			k = es.PrivateNameOf(k).Description.Value()
		}
		es.SetFunctionName(frm.agent, es.ObjectOf(fv), k, prefix)
		return fv
	}
}

// compileCreateUnmappedArgumentsObject makes the arguments object of a call with no arguments.
func compileCreateUnmappedArgumentsObject(*compiler, *ir.OpCall) expr {
	return func(frm *frame) value.Value { return es.CreateUnmappedArgumentsObject(frm.agent, nil).Value() }
}

func compileGetTemplateObject(cp *compiler, call *ir.OpCall) expr {
	u, site := cp.unit, cp.unit.templates[int(litOf(call.Args[0]).Num)]
	return func(frm *frame) value.Value {
		key := templateKey{realm: frm.agent.Realm(), site: site}
		if t := u.templateObjects[key]; t != nil {
			return t.Value()
		}
		t := exec.TemplateObject(frm.agent, site)
		u.templateObjects[key] = t
		return t.Value()
	}
}

// compileSubstitutionTemplate takes the head, the first substitution, a middle and a substitution for each of the
// others, and the tail.
func compileSubstitutionTemplate(cp *compiler, call *ir.OpCall) expr {
	parts := cp.exprs(call.Args)
	head, first, spans, tail := parts[0], parts[1], parts[2:len(parts)-1], parts[len(parts)-1]
	return func(frm *frame) value.Value {
		// Joins from the left, which avoids a copy of both parts at each append, and throws only where the steps of the
		// specification form a string past the longest one.
		s, fits := value.Concat(head(frm).Str(), first(frm).Str())
		rest := 0
		for i := 0; i < len(spans); i += 2 {
			middle, last := spans[i](frm).Str(), spans[i+1](frm).Str()
			s, fits = join(s, fits, middle, last)
			if rest += middle.Len() + last.Len(); rest > value.MaxLength {
				es.ThrowInvalidStringLength(frm.agent)
			}
		}
		if s, fits = join(s, fits, tail(frm).Str()); !fits {
			es.ThrowInvalidStringLength(frm.agent)
		}
		return s.Value()
	}
}

// join adds parts to s while it still fits in the longest string.
func join(s value.String, fits bool, parts ...value.String) (value.String, bool) {
	for _, part := range parts {
		if fits {
			s, fits = value.Concat(s, part)
		}
	}
	return s, fits
}

// compileImportCall compiles EvaluateImportCall, which hands the module request to the host.
func compileImportCall(cp *compiler, call *ir.OpCall) expr {
	specifier := cp.expr(call.Args[0])
	var options expr
	if len(call.Args) > 1 {
		options = cp.expr(call.Args[1])
	}
	return func(frm *frame) value.Value {
		spec := specifier(frm)
		opts := value.Undefined()
		if options != nil {
			opts = options(frm)
		}
		in := frm.fn.in
		return exec.EvaluateImportCall(frm.agent, in.state, in, frm.fn.unit.referrer, spec, opts)
	}
}

func compileImportMeta(cp *compiler, _ *ir.OpCall) expr {
	return func(frm *frame) value.Value {
		return exec.ImportMeta(frm.agent, frm.fn.in.state, cp.unit.module).Value()
	}
}

func compilePrivateIn(cp *compiler, call *ir.OpCall) expr {
	pn, obj, name := cp.binding(identRef(call.Args[0])), cp.expr(call.Args[1]), call.SourceName
	return func(frm *frame) value.Value {
		v := obj(frm)
		return value.Bool(es.PrivateInOperator(frm.agent, es.PrivateNameOf(pn.read(frm)), v, name))
	}
}

func forInStart(a *es.Agent, v value.Value) value.Value {
	var o *es.Object
	if !v.IsNullish() {
		o = es.ToObject(a, v, "")
	}
	return internal(es.EnumerateObjectProperties(o))
}

func compileDebugger(*compiler, *ir.OpCall) expr {
	return func(*frame) value.Value { return value.Undefined() }
}

func compileAnnexBDefinable(_ *compiler, call *ir.OpCall) expr {
	name := litString(call.Args[0])
	return func(frm *frame) value.Value { return value.Bool(frm.defs == nil || frm.defs[name]) }
}

func compileRegExpCreate(_ *compiler, call *ir.OpCall) expr {
	pattern, flags := literal(litOf(call.Args[0])), literal(litOf(call.Args[1]))
	var site any
	return func(frm *frame) value.Value {
		if frm.agent.RegExpCreate == nil {
			frm.agent.ThrowTypeError("regular expressions are not available in this agent")
		}
		return frm.agent.RegExpCreate(frm.agent, pattern.Str(), flags.Str(), &site).Value()
	}
}

func compileThrowError(_ *compiler, call *ir.OpCall) expr {
	kind, msg := litString(call.Args[0]), litString(call.Args[1])
	t := es.Error
	switch kind {
	case "EvalError":
		t = es.EvalError
	case "RangeError":
		t = es.RangeError
	case "ReferenceError":
		t = es.ReferenceError
	case "SyntaxError":
		t = es.SyntaxError
	case "TypeError":
		t = es.TypeError
	}
	return func(frm *frame) value.Value {
		frm.agent.ThrowError(t, msg)
		return value.Undefined()
	}
}

// The positions of the static arguments of some operations.
const (
	prefixArg     = 2 // The prefix of SetFunctionName.
	firstExcluded = 2 // The first excluded key of CopyDataProperties.
)

func litOf(e ir.Expr) *ir.Lit {
	lit, _ := e.(*ir.Lit)
	return lit
}

func litString(e ir.Expr) string { return litOf(e).Str }

func identRef(e ir.Expr) ir.Ref {
	id, _ := e.(*ir.Ident)
	return id.Ref
}
