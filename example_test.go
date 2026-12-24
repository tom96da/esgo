// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package esgo_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/tom96da/esgo"
)

type globalFunctions struct{}

func (globalFunctions) print(a *esgo.Agent, args []esgo.Value) esgo.Value {
	fmt.Println(a.ToString(esgo.Argument(args, 0)).ToGo())
	return esgo.Undefined()
}

var globals = esgo.BuiltinObject[globalFunctions]{
	Properties: []esgo.Property[globalFunctions]{
		{Name: "print", Length: 1, Method: globalFunctions.print},
	},
}

func Example() {
	a := &esgo.Agent{}
	if err := globals.Extend(a.Realm(), a.Realm().Global()); err != nil {
		fmt.Println(err)
		return
	}
	s, err := a.ParseScript(`print("1 + 2 = " + (1 + 2))`, "main.js")
	if err != nil {
		fmt.Println(err)
		return
	}
	if _, err := a.ScriptEvaluation(context.Background(), s); err != nil {
		fmt.Println(err)
	}
	// Output: 1 + 2 = 3
}

func ExampleAgent_ScriptEvaluation() {
	a := &esgo.Agent{}
	s, err := a.ParseScript(`while (true) {}`, "loop.js")
	if err != nil {
		fmt.Println(err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = a.ScriptEvaluation(ctx, s)
	fmt.Println(errors.Is(err, context.DeadlineExceeded))
	// Output: true
}
