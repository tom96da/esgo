# esgo

An embeddable ECMAScript engine that runs on the Go runtime.

- Run JavaScript scripts in Go programs on an engine written in Go
- Define ECMAScript objects statically as Go structs and add them to the global object
- Call Go functions from JavaScript and pass values between the two
- Start with the zero `Agent`, which needs no setup

## Status

This is version 0.0.1, an early release. The API may change between versions.

## Install

esgo needs Go 1.26 or later.

```
go get github.com/tom96da/esgo
```

## Example

```go
package main

import (
	"context"
	"fmt"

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

func main() {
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
}
```

It prints `1 + 2 = 3`. The [package documentation](https://pkg.go.dev/github.com/tom96da/esgo) has more examples.

## Using an agent

- An `Agent` runs scripts in its own realm. The zero `Agent` is ready to use.
- One goroutine uses an agent at a time. Any goroutine may call `Interrupt`.
- Go code reads and writes ECMAScript values inside a host function or inside `RunJob`.
- `ScriptEvaluation` returns when the script ends or when its context ends.
- An exception that no code catches comes back as an `*UncaughtError`.
- Agents share no objects. Many agents can run in parallel, each on its own goroutine.

## Memory

esgo leaves memory to Go's garbage collector. When the system cannot give a large allocation, such as a big
`ArrayBuffer`, the engine throws a `RangeError`. Small allocations are not checked.

Setting a memory limit for Go, such as `GOMEMLIMIT`, is left to the program. Deep calls throw a `RangeError`, and
`SetDepthLimit` changes the limit.

## Not yet available

- Intl (ECMA-402)
- Temporal
- `SharedArrayBuffer` and `Atomics`
- `WeakRef` and `FinalizationRegistry`
- `DisposableStack` and `AsyncDisposableStack`
- Modules through the API. Only scripts can run.

## Platforms

esgo is checked with Test262 on

- Linux (amd64, arm64)
- macOS (arm64)
- Windows (amd64)
- js/wasm in Node.js

## License

Licensed under either of

- Apache License, Version 2.0 ([LICENSE-APACHE](LICENSE-APACHE))
- MIT license ([LICENSE-MIT](LICENSE-MIT))

at your option.
