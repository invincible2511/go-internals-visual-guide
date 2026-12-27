---
title: How Go package initialization order works
description: How Go orders package initialization, package-level variable initialization by dependency, init functions, and the order the Go 1.21 spec made precise.
---

# How Go package initialization order works: dependencies first, then declarations

> [!TIP]
> **In one minute**
>
> - Before `main` runs, Go initializes every package exactly once, and each package only after all the packages it imports.
> - Since Go 1.21 the order of unrelated packages is defined too: sorted by import path, taking the first one whose imports are all done.
> - Inside a package, variables go first, in dependency order rather than top to bottom. Then every `init` function runs, in source order.
> - So keep `init` light (it runs for every importer, even tests, and cannot return an error), and express real ordering needs as imports.

Before `main` runs, Go initializes every package in the program. The order is
not an accident of the linker: the language specification defines it, and Go
1.21 tightened it so that the result no longer varies between builds. This
chapter covers the order between packages, the order of variables inside one
package, and where `init` functions fit.

Example code: [`examples/16-package-init-order`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/16-package-init-order)

## What the example shows

```text
$ go run ./examples/16-package-init-order
 1 beta var
 2 beta init
 3 alpha var (after beta var)
 4 alpha init
 5 gamma var
 6 gamma init
 7 main var x
 8 main var y
 9 main var total
10 main var w
11 main var viaFunc
12 main init 1
13 main init 2
```

(Go 1.25.0.) `main` imports `alpha`, `gamma` and `trace`. `alpha` imports
`beta`. Each package records a step in a shared `trace` package when its
variable is initialized and when its `init` runs. `beta` goes before `alpha`
because `alpha` needs it, even though `alpha` sorts first by import path.

## Order between packages

A package is initialized only after every package it imports. The spec
([Package initialization](https://go.dev/ref/spec#Package_initialization))
says that before Go 1.21 the order of independent packages was unspecified.
Since Go 1.21 it is defined:

1. Sort all packages in the program by import path.
2. Repeatedly pick the first package in that list that has no uninitialized
   imports, and initialize it.
3. Stop when every package is done.

```mermaid
flowchart TD
    S["sorted list: alpha, beta, gamma, trace"] --> P1["trace: only package with no pending imports"]
    P1 --> P2["alpha is first, but needs beta: skip. beta is ready"]
    P2 --> P3["alpha: now ready and first in the list"]
    P3 --> P4["gamma"]
    P4 --> P5["main, always last"]
```

Each package is initialized once, however many packages import it. The
standard library goes through the same process, which is why `fmt` and `os`
are ready by the time your code starts.

## Order inside a package

Inside one package, the sequence is:

1. All package-level variables, in dependency order.
2. All `init` functions, in the order they appear to the compiler.

Variables are not initialized top to bottom. The spec says the compiler
repeatedly selects the earliest variable in declaration order that is ready,
meaning it has no initialization expression or its expression depends on no
uninitialized variable. In the example, `total` is declared first, but its
expression uses `x` and `y`, so `x` goes first, then `y`, and only then
`total`.

```mermaid
flowchart TD
    A["declared: total, x, y, viaFunc, w"] --> B["x: ready, earliest ready"]
    B --> C["y: total still waits on y"]
    C --> D["total: x and y done"]
    D --> E["w: viaFunc waits on w through readW"]
    E --> F["viaFunc"]
    F --> G["init functions, in source order"]
```

A dependency is any reference to a variable or function, and references
through functions count. `viaFunc` calls `readW`, which reads `w`, so `w` is
initialized before `viaFunc` even though the variable name never appears in
`viaFunc`'s own expression. Method values and method expressions count too.
References are followed transitively, but only by name in the source: a call
through an interface or a function value is not followed.

## init functions

A package can have any number of `init` functions, including several in one
file. They cannot be called or referenced. They run after all variables of
the package are initialized, in the order the source files are presented to
the compiler (the `go` tool sorts file names) and, within a file, top to
bottom. The example's `main init 1` and `main init 2` show that two `init`
functions in one file run in source order.

Since an imported package finishes completely, `init` functions included,
before the importer begins, an `init` can rely on every import being ready.

## Common mistakes

- **Relying on the order between independent packages.** The order is defined
  since Go 1.21, but it follows import paths, so renaming a package can change
  it. Express real needs as imports.
- **Relying on file order for variable setup.** The tool sorts file names
  today, but dependency order, not file order, decides variables.
- **Heavy work in `init`.** It runs for everyone who imports the package,
  including tests and tools that never call it, and it cannot return an error.
- **Blank imports for side effects.** `import _ "pkg"` still runs that
  package's initialization. This is how database drivers register themselves.
- **Cycles.** Variables that depend on each other through a function are
  rejected at compile time as an initialization cycle.

## Simplifications in this chapter

- The runtime side (`runtime.main` running the init tasks the linker builds,
  and the `GODEBUG=inittrace=1` output) is not walked through.
- Initialization of variables with several results (`var a, b = f()`) and
  blank variables is not shown.
- File order with build constraints and cgo is not covered.
- The tests assert the full recorded order, which is deterministic and needs
  no timing.

## Common misconceptions

- **"Variables initialize in the order they are written."** They initialize
  in dependency order, using declaration order only to break ties.
- **"`init` runs when the package is first used."** It runs once, before
  `main`, whether or not anything calls into the package.
- **"The order of my import lines decides initialization."** Dependencies and
  sorted import paths decide it.
- **"Importing a package twice runs its `init` twice."** Each package is
  initialized once.

## Check yourself

<details markdown="1">
<summary>1. Why does <code>beta</code> initialize before <code>alpha</code> in the example?</summary>

`alpha` imports `beta`, and a package waits for all its imports, even though
`alpha` sorts first.
</details>

<details markdown="1">
<summary>2. In what order do <code>x</code>, <code>y</code> and <code>total</code> initialize?</summary>

`x`, `y`, `total`. `total` is declared first but depends on both.
</details>

<details markdown="1">
<summary>3. Do references through a function create dependencies?</summary>

Yes. A variable that calls a function depends on every variable that function
references, transitively.
</details>

<details markdown="1">
<summary>4. What did Go 1.21 change?</summary>

The spec now defines the order of independent packages: sorted by import path,
picking the first one whose imports are all initialized.
</details>

## References

- [The Go specification: Package initialization](https://go.dev/ref/spec#Package_initialization)
- [The Go specification: Program initialization and execution](https://go.dev/ref/spec#Program_initialization_and_execution)
- [Go 1.21 release notes](https://go.dev/doc/go1.21): the order in which packages are initialized is now specified
- Go source at go1.25.0: [`runtime/proc.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go) (`doInit`, `main`)

## Next

Next: [How Go profiling works](17-profiling.md), which covers CPU, heap, block,
mutex and goroutine profiles and the pprof format.
