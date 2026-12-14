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

// opCompiler compiles one operation of the IR's table.
type opCompiler func(cp *compiler, call *ir.OpCall) expr

// unaryFunc is an operation of one value.
type unaryFunc func(c *es.Agent, a value.Value) value.Value

// opTable holds the compilers of the operations, built on first use, as they refer back to the compiler.
//
//nolint:gochecknoglobals // a fixed table, in the order of the IR's operations
var opTable struct {
	once      sync.Once
	compilers map[ir.Op]opCompiler
}

func opCompilers() map[ir.Op]opCompiler {
	opTable.once.Do(func() { opTable.compilers = makeOpCompilers() })
	return opTable.compilers
}

//nolint:funlen // one entry for each IR operation, and a table in parts no longer shows that every operation has one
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
		ir.OpToString: unaryOp(func(c *es.Agent, a value.Value) value.Value { return es.ToString(c, a).Value() }),
		ir.OpToObject: namedOp(func(c *es.Agent, a value.Value, name string) value.Value {
			return es.ToObject(c, es.RequireObjectCoercible(c, a, name)).Value()
		}),
		ir.OpToPropertyKey: unaryOp(func(c *es.Agent, a value.Value) value.Value {
			return es.ToPropertyKey(c, a).Value()
		}),
		ir.OpRequireObjectCoercible: namedOp(es.RequireObjectCoercible),
		ir.OpCopyDataProperties:     compileCopyDataProperties,
		ir.OpPrivateFieldAdd:        compilePrivateFieldAdd,
		ir.OpDefineField: valueOp(func(c *es.Agent, args []value.Value) value.Value {
			es.CreateDataPropertyOrThrow(c, es.ObjectOf(args[0]), es.ToPropertyKey(c, args[1]), args[2])
			return value.Undefined()
		}),
		ir.OpGetAsyncIterator: namedOp(func(c *es.Agent, a value.Value, name string) value.Value {
			return internal(es.GetIterator(c, a, es.IteratorAsync, name))
		}),
		ir.OpGetIterator: namedOp(func(c *es.Agent, a value.Value, name string) value.Value {
			return internal(es.GetIterator(c, a, es.IteratorSync, name))
		}),
		ir.OpIteratorCallNext: internalOf(iteratorCallNext),
		ir.OpIteratorComplete: unaryOp(func(c *es.Agent, a value.Value) value.Value {
			return value.Bool(es.IteratorComplete(c, es.CheckIteratorResult(c, a)))
		}),
		ir.OpIteratorValue: unaryOp(func(c *es.Agent, a value.Value) value.Value {
			return es.IteratorValue(c, es.CheckIteratorResult(c, a))
		}),
		ir.OpIteratorStepValue: internalOf(func(frm *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			v, _ := es.IteratorStepValue(frm.c, x)
			return v
		}),
		ir.OpCheckObject: unaryOp(func(c *es.Agent, a value.Value) value.Value {
			es.CheckReturnResult(c, a)
			return a
		}),
		ir.OpIteratorClose: internalOf(func(frm *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			es.IteratorClose(frm.c, x)
			return value.Undefined()
		}),
		ir.OpIteratorCloseOnThrow: internalOf(func(frm *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			es.IteratorCloseOnThrow(frm.c, x)
			return value.Undefined()
		}),
		ir.OpIteratorReturnMethod: internalOf(func(frm *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			return es.GetMethod(frm.c, x.Iterator.Value(), value.KeyFromGo("return"))
		}),
		ir.OpIteratorToList: internalOf(func(frm *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			return internal(es.IteratorToList(frm.c, x))
		}),
		ir.OpAddDisposableResource: compileAddDisposableResource,
		ir.OpDisposeCall: internalOf(func(frm *frame, x *es.DisposableResource, _ []value.Value) value.Value {
			return x.Dispose(frm.c)
		}),
		ir.OpDisposeHasMethod: internalOf(func(_ *frame, x *es.DisposableResource, _ []value.Value) value.Value {
			return value.Bool(x.HasMethod())
		}),
		ir.OpDisposeIsAsync: internalOf(func(_ *frame, x *es.DisposableResource, _ []value.Value) value.Value {
			return value.Bool(x.Async)
		}),
		ir.OpDisposeNext: internalOf(disposeNext),
		ir.OpDisposeResources: internalOf(func(frm *frame, x *es.DisposeCapability, args []value.Value) value.Value {
			x.DisposeResources(frm.c, es.ToBoolean(args[0]), args[1])
			return value.Undefined()
		}),
		ir.OpSuppressError: valueOp(func(c *es.Agent, args []value.Value) value.Value {
			return es.SuppressError(c, es.ToBoolean(args[0]), args[1], args[2])
		}),
		ir.OpIteratorToArray: internalOf(func(frm *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			return es.CreateArrayFromList(frm.c, es.IteratorToList(frm.c, x)).Value()
		}),
		ir.OpNewDisposableResourceStack: func(*compiler, *ir.OpCall) expr {
			return func(*frame) value.Value { return internal(&es.DisposeCapability{}) }
		},
		ir.OpSetFunctionName:   compileSetFunctionName,
		ir.OpGetTemplateObject: compileGetTemplateObject,
		ir.OpCallThisValue: internalOf(func(_ *frame, x *reference, _ []value.Value) value.Value {
			return x.thisValue()
		}),
		ir.OpGetSuperConstructor: unaryOp(es.GetSuperConstructor),
		ir.OpIsUndefinedOrNull: unaryOp(func(_ *es.Agent, a value.Value) value.Value {
			return value.Bool(a.IsNullish())
		}),
		ir.OpImportCall: compileImportCall,
		ir.OpImportMeta: compileImportMeta,
		ir.OpPrivateIn:  compilePrivateIn,
		ir.OpForInNext: internalOf(func(frm *frame, x *es.ForInIterator, _ []value.Value) value.Value {
			return x.Next(frm.c)
		}),
		ir.OpForInStart: unaryOp(forInStart),
		ir.OpClassHeritage: namedOp(func(c *es.Agent, a value.Value, name string) value.Value {
			return internal(classHeritage(c, a, name))
		}),
		ir.OpAnnexBDefinable: compileAnnexBDefinable,
		ir.OpRegExpCreate:    compileRegExpCreate,
		ir.OpDebugger:        compileDebugger,
		ir.OpIteratorDone: internalOf(func(_ *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			return value.Bool(x.Done)
		}),
		ir.OpIteratorObject: internalOf(func(_ *frame, x *es.IteratorRecord, _ []value.Value) value.Value {
			return x.Iterator.Value()
		}),
		ir.OpThrowError: compileThrowError,
	}
}

func (cp *compiler) opCall(call *ir.OpCall) expr { return opCompilers()[call.Op](cp, call) }

// internal holds a record of the engine as a value.
func internal(x any) value.Value { return (&es.Internal{V: x}).Value() }

func unaryOp(f unaryFunc) opCompiler {
	return func(cp *compiler, call *ir.OpCall) expr {
		a := cp.expr(call.Args[0])
		return func(frm *frame) value.Value { return f(frm.c, a(frm)) }
	}
}

// namedOp compiles an operation of one argument that a message names by the source name of the call.
func namedOp(f func(c *es.Agent, a value.Value, name string) value.Value) opCompiler {
	return func(cp *compiler, call *ir.OpCall) expr {
		a, name := cp.expr(call.Args[0]), call.SourceName
		return func(frm *frame) value.Value { return f(frm.c, a(frm), name) }
	}
}

// valueOp compiles an operation that takes its arguments as values in order.
func valueOp(f func(c *es.Agent, args []value.Value) value.Value) opCompiler {
	return func(cp *compiler, call *ir.OpCall) expr {
		args := cp.exprs(call.Args)
		return func(frm *frame) value.Value {
			vals := make([]value.Value, len(args))
			for i, a := range args {
				vals[i] = a(frm)
			}
			return f(frm.c, vals)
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
			for i, a := range rest {
				vals[i] = a(frm)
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
		for i, a := range args[firstExcluded:] {
			excluded[i] = es.ToPropertyKey(frm.c, a(frm))
		}
		es.CopyDataProperties(frm.c, es.ObjectOf(target), source, excluded)
		return target
	}
}

func compilePrivateFieldAdd(cp *compiler, call *ir.OpCall) expr {
	obj, name, v := cp.expr(call.Args[0]), cp.binding(identRef(call.Args[1])), cp.expr(call.Args[2])
	return func(frm *frame) value.Value {
		o := obj(frm)
		pn := es.PrivateNameOf(name.read(frm))
		es.PrivateFieldAdd(frm.c, es.ObjectOf(o), pn, v(frm))
		return value.Undefined()
	}
}

func iteratorCallNext(frm *frame, rec *es.IteratorRecord, args []value.Value) value.Value {
	return es.Call(frm.c, rec.NextMethod, rec.Iterator.Value(), args...)
}

func compileAddDisposableResource(cp *compiler, call *ir.OpCall) expr {
	stack, v, name := cp.expr(call.Args[0]), cp.expr(call.Args[1]), call.SourceName
	async := litString(call.Args[2]) == "async-dispose"
	return func(frm *frame) value.Value {
		dc, _ := es.InternalOf(stack(frm)).V.(*es.DisposeCapability)
		dc.AddDisposableResource(frm.c, v(frm), async, name)
		return value.Undefined()
	}
}

// disposeNext gives the last resource, removed from the scope, and undefined when none is left.
func disposeNext(_ *frame, dc *es.DisposeCapability, _ []value.Value) value.Value {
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
		es.SetFunctionName(frm.c, es.ObjectOf(fv), k, prefix)
		return fv
	}
}

func compileGetTemplateObject(cp *compiler, call *ir.OpCall) expr {
	u, site := cp.unit, cp.unit.templates[int(litOf(call.Args[0]).Num)]
	return func(frm *frame) value.Value {
		key := templateKey{realm: frm.c.Realm(), site: site}
		if t := u.templateObjects[key]; t != nil {
			return t.Value()
		}
		t := exec.TemplateObject(frm.c, site)
		u.templateObjects[key] = t
		return t.Value()
	}
}

// compileImportCall compiles EvaluateImportCall, which hands the module request to the host.
func compileImportCall(cp *compiler, call *ir.OpCall) expr {
	specifier := cp.expr(call.Args[0])
	var options expr
	if len(call.Args) > 1 {
		options = cp.expr(call.Args[1])
	}
	return func(frm *frame) value.Value {
		c := frm.c
		referrer := frm.fn.unit.referrer
		if referrer.Module == nil && referrer.Script == nil {
			referrer.Realm = c.Realm()
		}
		spec := specifier(frm)
		opts := value.Undefined()
		if options != nil {
			opts = options(frm)
		}
		capability := es.NewPromiseCapabilityIntrinsic(c)
		var request ir.ModuleRequest
		thrown := c.Catch(func() {
			request.Specifier = es.ToString(c, spec).ToWTF8()
			request.Attributes = exec.ImportAttributes(c, opts, frm.fn.in.state.Hooks.ImportAttributes)
		})
		if thrown != nil {
			es.Call(c, capability.Reject, value.Undefined(), thrown.Value)
			return capability.Promise.Value()
		}
		importCall(frm.fn.in, c, referrer, request, capability)
		return capability.Promise.Value()
	}
}

func importCall(in *Interp, c *es.Agent, referrer exec.Referrer, request ir.ModuleRequest,
	capability *es.PromiseCapability,
) {
	if in.state.Hooks.ImportCall == nil {
		es.Call(c, capability.Reject, value.Undefined(),
			es.NewError(c, es.TypeError, "the host does not load modules").Value())
		return
	}
	in.state.Hooks.ImportCall(c, referrer, request, capability)
}

func compileImportMeta(cp *compiler, _ *ir.OpCall) expr {
	return func(frm *frame) value.Value {
		m := cp.unit.module
		if m.ImportMeta == nil {
			m.ImportMeta = es.NewObject(frm.c, nil)
			if hook := frm.fn.in.state.Hooks.ImportMeta; hook != nil {
				hook(frm.c, m.ImportMeta, m)
			}
		}
		return m.ImportMeta.Value()
	}
}

func compilePrivateIn(cp *compiler, call *ir.OpCall) expr {
	pn, obj, name := cp.binding(identRef(call.Args[0])), cp.expr(call.Args[1]), call.SourceName
	return func(frm *frame) value.Value {
		v := obj(frm)
		return value.Bool(es.PrivateInOperator(frm.c, es.PrivateNameOf(pn.read(frm)), v, name))
	}
}

func forInStart(c *es.Agent, v value.Value) value.Value {
	var o *es.Object
	if !v.IsNullish() {
		o = es.ToObject(c, v)
	}
	return internal(es.EnumerateObjectProperties(o))
}

func compileAnnexBDefinable(_ *compiler, call *ir.OpCall) expr {
	name := litString(call.Args[0])
	return func(frm *frame) value.Value { return value.Bool(frm.defs == nil || frm.defs[name]) }
}

func compileRegExpCreate(_ *compiler, call *ir.OpCall) expr {
	pattern, flags := literal(litOf(call.Args[0])), literal(litOf(call.Args[1]))
	return func(frm *frame) value.Value {
		ctor := frm.c.Realm().Intrinsic(es.RegExp)
		if ctor == nil {
			frm.c.ThrowSyntaxError("regular expressions are not available")
		}
		return es.Construct(frm.c, ctor, []value.Value{pattern, flags}, nil)
	}
}

// compileDebugger compiles debugger, which does nothing without a debugger attached.
func compileDebugger(*compiler, *ir.OpCall) expr {
	return func(*frame) value.Value { return value.Undefined() }
}

func compileThrowError(_ *compiler, call *ir.OpCall) expr {
	kind, msg := litString(call.Args[0]), litString(call.Args[1])
	t := es.Error
	for i, name := range []string{"Error", "EvalError", "RangeError", "ReferenceError", "SyntaxError", "TypeError"} {
		if name == kind {
			t = es.ErrorType(i)
		}
	}
	return func(frm *frame) value.Value {
		frm.c.ThrowError(t, msg)
		return value.Undefined()
	}
}

// The positions of arguments that operations take apart.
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
