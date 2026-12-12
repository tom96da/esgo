# Architecture

esgo is an ECMAScript runtime written in Go. This document describes only the core concepts.

## Goals

- **Easy to hack on.** Modifying the language and validating TC39 proposals should be quick.
- **Test262 conformance** as the long-term goal (100%), with no short-term target.
- **Go is the runtime.** Memory management is Go's GC, concurrency is goroutines, and machine code comes from Go's code generator. esgo adds the ECMAScript syntax and semantics.
- **Multi-core from JavaScript.** Go's concurrency is available to JavaScript programs.
- **Aim high on speed.** Statically typed code should run close to native Go.

## Layers

```
 source (JS / TS)
      │
      ▼
 ┌────────────────────────┐   hackable: own ECMAScript parser, early errors,
 │ Frontend               │   proposal syntax behind feature flags
 └───────────┬────────────┘   (TypeScript: see below)
             ▼
 ┌────────────────────────┐   the contract between frontend and backends:
 │ Core IR                │   a small, spec-shaped, language-level tree
 └───────────┬────────────┘
     ┌───────┴────────┐
     ▼                ▼
 Interpreter      Optimizing compiler      both use the same
 (starts here)    (Go's compiler)          ┌─────────────────────┐
     └───────┬────────┘                    │ Semantic runtime    │
             └────────────────────────────►│ values, objects,    │
                                           │ builtins, realms    │
                                           └─────────────────────┘
```

- Frontend: the part people modify most. A new syntax is added here and lowered to existing Core IR forms whenever possible.
- Core IR: deliberately small and stable. Most proposals need no new node, and a new intrinsic is preferred over a new node. If a proposal does need one, the interpreter supports it first and the compiler follows later.
- Semantic runtime: the object model and the ECMAScript algorithms. It is a Go library shared by every backend, so semantics are written once.
- Backends: interchangeable executors of the Core IR.

Proposals sit behind flags named after Test262's `features` metadata, so a proposal can be added, changed, or removed in isolation. Finished (stage 4) syntax is always on. A flag reaches every consumer: the parser, the module loader, the builtin library and the realm.

## Execution

When a program runs, everything starts in the interpreter. Code that gets hot is compiled in the background with Go's compiler and swapped in while the program runs. Compiled code is loaded into the running process, so no separate build step is needed. Go's compiler is the code generator inside the process, so esgo produces no Go source and is not a transpiler.

Compiled and interpreted code can call each other, so a function can switch tiers at any call. There is no deoptimization. Guards with generic fallbacks handle type changes.

Statically typed code compiles to native Go types, and dynamic code compiles against the semantic runtime. The compiler is optional. Without it, esgo is a plain Go module with only the interpreter.

## Layers of the distribution

esgo is one project with one name. What other projects call editions are layers on the same core, shipped as Go modules. The engine depends on no other layer.

| Layer | Go import path | Contents |
|---|---|---|
| Engine | `esgo` (the module root) | Pure ECMAScript engine with the interpreter. No host features. The Test262 target and the embedding library. |
| Compiler | one module per Go minor version, opt-in | Go's compiler and the loader for run-time and ahead-of-time compilation. |
| TypeScript | `esgo/ts` | TypeScript support. |
| Runtime | `esgo/rt` | An application of the engine: Web standard APIs and Node.js compatibility. |

The compiler layer is built from forks of Go and of goloader, each kept in its own repository. The ECMAScript semantics stay in esgo.

Host features are added only through the engine's public interface: host hooks for the host-defined operations of the specification and for the engine's own events, such as error creation and uncaught exceptions, and the Go interoperability below. `esgo/rt` uses the same interface that embedders use.

## TypeScript

TypeScript type information comes from the Go port of the TypeScript compiler. The TypeScript frontend lowers to the same Core IR, annotated with types. The ECMAScript parser stays independent of it.

esgo supports a strict TypeScript subset, checked with TypeScript's `strict` option. The unsound parts of the language are not supported, an `as` conversion that cannot hold is an error, a downcast is checked at run time, and unsupported constructs fail at compile time. Because types are then trustworthy, the optimizing compiler emits native Go types without guards. A value is checked only where it enters typed code from dynamic code.

Code known only at run time (`eval`, `new Function`, dynamic `import`) runs on the interpreter, and so do the functions that use direct `eval` or need dynamic name lookup, which the frontend's scope analysis marks exactly. Such code is an **island**, separated from the statically compiled code by explicit, checked boundaries. An ahead-of-time build of a program with no islands ships without the interpreter.

## Concurrency

One agent runs on one goroutine and owns its objects. Objects are not shared between agents by default, which fits JavaScript's run-to-completion model.

Multi-core comes from running many agents in parallel. Agents talk to each other by message passing and `SharedArrayBuffer`/`Atomics`.

## Go interoperability

Go functions, structs, and channels can be exposed to JavaScript. Reflection provides the easy path, and generated bindings provide the fast path. Statically typed compiled code can use Go values without conversion.

Go code calls into an agent only through its job queue, and Go's asynchronous results can be awaited from JavaScript as Promises.
