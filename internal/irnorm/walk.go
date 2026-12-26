// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package irnorm

import "github.com/tom96da/esgo/internal/ir"

// eachExpr calls visit on an expression and, while visit returns true, on the expressions inside it. It enters the
// statements of a StmtExpr but never a nested function.
//
//nolint:cyclop,funlen // one case per node type, and a switch in parts no longer shows that every type has one
func eachExpr(expr ir.Expr, visit func(ir.Expr) bool) {
	if expr == nil || !visit(expr) {
		return
	}
	switch node := expr.(type) {
	case *ir.Member:
		eachExpr(node.Obj, visit)
		eachExpr(node.Key, visit)
	case *ir.SuperMember:
		eachExpr(node.Key, visit)
	case *ir.PrivateMember:
		eachExpr(node.Obj, visit)
	case *ir.Call:
		eachExpr(node.This, visit)
		eachExpr(node.Callee, visit)
		eachList(node.Args, visit)
	case *ir.New:
		eachExpr(node.Callee, visit)
		eachList(node.Args, visit)
	case *ir.SuperCall:
		eachExpr(node.Func, visit)
		eachList(node.Args, visit)
	case *ir.DirectEval:
		eachExpr(node.CalleeValue, visit)
		eachList(node.Args, visit)
	case *ir.Unary:
		eachExpr(node.X, visit)
	case *ir.Binary:
		eachExpr(node.L, visit)
		eachExpr(node.R, visit)
	case *ir.Logical:
		eachExpr(node.L, visit)
		eachExpr(node.R, visit)
	case *ir.Cond:
		eachList([]ir.Expr{node.Test, node.Then, node.Else}, visit)
	case *ir.Seq:
		eachList(node.List, visit)
	case *ir.StmtExpr:
		eachStmt(node.Body, visit)
		eachExpr(node.Result, visit)
	case *ir.Assign:
		eachExpr(node.Target, visit)
		eachExpr(node.Value, visit)
	case *ir.Update:
		eachExpr(node.Target, visit)
	case *ir.ObjectLit:
		for _, p := range node.Props {
			eachExpr(p.Key, visit)
			eachExpr(p.Value, visit)
		}
	case *ir.ArrayLit:
		eachList(node.Elems, visit)
	case *ir.Spread:
		eachExpr(node.X, visit)
	case *ir.Class:
		eachExpr(node.Heritage, visit)
		for _, el := range node.Elems {
			eachExpr(el.Key, visit)
		}
	case *ir.Yield:
		eachExpr(node.X, visit)
	case *ir.Await:
		eachExpr(node.X, visit)
	case *ir.OpCall:
		eachList(node.Args, visit)
	}
}

func eachList(list []ir.Expr, visit func(ir.Expr) bool) {
	for _, e := range list {
		eachExpr(e, visit)
	}
}

// eachStmt calls visit on the expressions of s and of the statements inside it.
func eachStmt(s ir.Stmt, visit func(ir.Expr) bool) {
	switch node := s.(type) {
	case *ir.Block:
		if node != nil {
			for _, st := range node.List {
				eachStmt(st, visit)
			}
		}
	case *ir.ExprStmt:
		eachExpr(node.X, visit)
	case *ir.If:
		eachExpr(node.Test, visit)
		eachStmt(node.Then, visit)
		eachStmt(node.Else, visit)
	case *ir.Loop:
		eachExpr(node.Test, visit)
		eachExpr(node.Update, visit)
		eachStmt(node.Body, visit)
	case *ir.Label:
		eachStmt(node.Body, visit)
	case *ir.Return:
		eachExpr(node.X, visit)
	case *ir.Throw:
		eachExpr(node.X, visit)
	case *ir.Try:
		eachStmt(node.Body, visit)
		eachStmt(node.Catch, visit)
		eachStmt(node.Finally, visit)
	}
}

// eachInnerStmt calls visit on s and on every statement inside it, outside expressions.
func eachInnerStmt(s ir.Stmt, visit func(ir.Stmt)) {
	if s == nil {
		return
	}
	visit(s)
	switch node := s.(type) {
	case *ir.Block:
		if node != nil {
			for _, st := range node.List {
				eachInnerStmt(st, visit)
			}
		}
	case *ir.If:
		eachInnerStmt(node.Then, visit)
		eachInnerStmt(node.Else, visit)
	case *ir.Loop:
		eachInnerStmt(node.Body, visit)
	case *ir.Label:
		eachInnerStmt(node.Body, visit)
	case *ir.Try:
		eachInnerStmt(node.Body, visit)
		if node.Catch != nil {
			eachInnerStmt(node.Catch, visit)
		}
		if node.Finally != nil {
			eachInnerStmt(node.Finally, visit)
		}
	}
}

// hasSuspension reports whether e suspends the running function, counting the statements of a StmtExpr.
func hasSuspension(e ir.Expr) bool {
	found := false
	eachExpr(e, func(node ir.Expr) bool {
		switch node.(type) {
		case *ir.Yield, *ir.Await:
			found = true
		}
		return !found
	})
	return found
}

// eachFunction calls visit on a function and on every function nested in it.
func eachFunction(function *ir.Function, visit func(*ir.Function)) {
	visit(function)
	inner := func(e ir.Expr) bool {
		switch node := e.(type) {
		case *ir.Closure:
			eachFunction(node.Fn, visit)
		case *ir.Class:
			eachClassFunction(node, visit)
		}
		return true
	}
	eachScopeFunction(function.ParamScope, visit)
	for _, s := range function.ParamInit {
		eachStmt(s, inner)
		eachBlockFunction(s, visit)
	}
	eachStmt(function.Body, inner)
	eachBlockFunction(function.Body, visit)
}

func eachClassFunction(c *ir.Class, visit func(*ir.Function)) {
	eachFunction(c.Ctor, visit)
	for _, el := range c.Elems {
		if el.Fn != nil {
			eachFunction(el.Fn, visit)
		}
	}
	for _, init := range []*ir.Function{c.InstanceInit, c.StaticInit} {
		if init != nil {
			eachFunction(init, visit)
		}
	}
}

// eachBlockFunction calls visit on the functions that the blocks in s hoist and on every function nested in them.
func eachBlockFunction(s ir.Stmt, visit func(*ir.Function)) {
	blocks := func(st ir.Stmt) {
		if b, ok := st.(*ir.Block); ok && b != nil {
			eachScopeFunction(b.Scope, visit)
		}
	}
	eachInnerStmt(s, blocks)
	eachStmt(s, func(e ir.Expr) bool {
		if se, ok := e.(*ir.StmtExpr); ok {
			eachInnerStmt(se.Body, blocks)
		}
		return true
	})
}

func eachScopeFunction(s *ir.Scope, visit func(*ir.Function)) {
	if s == nil {
		return
	}
	for _, init := range s.Funcs {
		eachFunction(init.Fn, visit)
	}
}

// maxID returns the largest loop or label ID of a function.
func maxID(function *ir.Function) int {
	largest := 0
	visit := func(s ir.Stmt) {
		switch node := s.(type) {
		case *ir.Loop:
			largest = max(largest, node.ID)
		case *ir.Label:
			largest = max(largest, node.ID)
		}
	}
	for _, s := range function.ParamInit {
		eachInnerStmt(s, visit)
	}
	eachInnerStmt(function.Body, visit)
	eachStmt(function.Body, func(e ir.Expr) bool {
		if se, ok := e.(*ir.StmtExpr); ok {
			eachInnerStmt(se.Body, visit)
		}
		return true
	})
	return largest
}
