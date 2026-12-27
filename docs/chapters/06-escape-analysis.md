---
title: Go escape analysis explained
description: Go escape analysis explained - how the compiler decides stack vs heap allocation, reading -gcflags=-m output, and measuring allocations.
---

# Go escape analysis explained: stack vs heap allocation

> [!TIP]
> **In one minute**
>
> - The compiler decides where each value lives: on the goroutine's stack (almost free) or on the heap (an allocation, plus later work for the garbage collector).
> - A value escapes when a pointer to it may outlive the function: its address is returned, stored in a global, or captured by a lasting closure.
> - `go build -gcflags=-m` shows each decision, and `-benchmem` or `testing.AllocsPerRun` measures the result. The decisions change between Go versions.
> - So returning a small struct by value often avoids an allocation, but only hot paths deserve this care: find them with a profiler first.

Go has no `new`-means-heap rule. The compiler decides where each value lives.
If it can prove a value is not used after the function returns, the value can
live on the goroutine's stack, which costs almost nothing and needs no garbage
collection. Otherwise it **escapes** to the heap.

Example code: [`examples/06-escape-analysis`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/06-escape-analysis)

## Why it matters

A stack allocation is a pointer bump that is undone when the function
returns. A heap allocation goes through the allocator and adds work for the
garbage collector later. In the example benchmarks, returning a small struct
by value took about 3 ns with 0 allocations; returning a pointer to it took
about 100 ns with 1 allocation (16 bytes). Absolute numbers vary by machine;
the gap is the point.

## What makes a value escape

The compiler builds a graph of where pointers flow. A value escapes when a
pointer to it may outlive the stack frame, or when the compiler cannot bound
its size.

```mermaid
flowchart TD
    V["a value created in f"] --> Q1{"is its address returned, or stored in a global or a heap object?"}
    Q1 -- yes --> HEAP["heap"]
    Q1 -- no --> Q2{"captured by a closure that outlives f?"}
    Q2 -- yes --> HEAP
    Q2 -- no --> Q3{"size known at compile time and not too large?"}
    Q3 -- no --> HEAP2["heap (Go 1.25: small sizes may use a stack buffer)"]
    Q3 -- yes --> Q4{"passed to code the compiler cannot see through, such as an interface method call?"}
    Q4 -- "yes, may be retained" --> HEAP
    Q4 -- no --> STACK["stack"]
```

This is a mental model, not the compiler's algorithm. The real analysis
works on data-flow graphs across function boundaries, using summaries of how
each callee treats its parameters.

## Reading `-gcflags=-m`

```text
$ go build -gcflags=-m ./examples/06-escape-analysis
main.go:27:2: moved to heap: p
main.go:35:7: &point{...} does not escape
main.go:44:13: make([]int, 64) does not escape
main.go:58:13: make([]int, n) does not escape
main.go:71:11: &point{...} escapes to heap
main.go:79:2: moved to heap: n
main.go:80:9: func literal escapes to heap
main.go:89:14: v escapes to heap
```

(Output from Go 1.25, trimmed.) How to read it:

| Message | Meaning |
|---|---|
| `moved to heap: p` | a local variable whose address outlives the function (`return &p`) |
| `&point{...} does not escape` | taking an address is fine if the pointer stays local |
| `make([]int, 64) does not escape` | constant size and local use: stack |
| `escapes to heap` on `&point{...}` | stored in a package-level variable |
| `moved to heap: n` + `func literal escapes` | a returned closure captures `n` by reference |
| `v escapes to heap` at a `fmt.Println` call | the value is converted to `any` and the interface may be retained |

Add `-m=2` to see the reason chain for each decision.

**"Does not escape" is not the same as "on the stack".** Look at
`make([]int, n) does not escape`. The slice never leaves the function, but `n`
is only known at run time. Go 1.25 reserves a 32-byte stack buffer for such a
`make` and uses it when the size fits; otherwise it allocates on the heap.
The test measures exactly that: `sumDynamic(4)` makes 0 allocations,
`sumDynamic(1000)` makes 1.

## Measuring instead of guessing

`testing.AllocsPerRun` turns these decisions into a test:

```go
{"value return",               0, func() { sinkInt = newPointValue(1, 2).X }},
{"pointer return",             1, func() { sinkPtr = newPointPtr(1, 2) }},
{"constant-size make",         0, func() { sinkInt = sumFixed() }},
{"dynamic-size make, large n", 1, func() { sinkInt = sumDynamic(1000) }},
{"dynamic-size make, small n", 0, func() { sinkInt = sumDynamic(4) }},
{"escaping closure",           2, func() { sinkInt = makeCounter()() }},
```

The closure costs two allocations: one for the captured variable and one for
the closure object. `go test -bench . -benchmem` reports the same thing as
`allocs/op`.

The example functions are marked `//go:noinline`. Without it, the compiler
would inline `newPointPtr` into its caller, and if the caller does not let the
pointer escape, the value stays on the caller's stack and the allocation
disappears. Inlining and escape analysis work together, which is why small
constructors returning pointers are often free in practice.

## Stacks are not fixed size

Putting more on the stack is safe because goroutine stacks grow. When a
function needs more stack than is left, the runtime allocates a larger stack
(usually double), copies the old one, and adjusts pointers into it. This is
also why Go never lets a heap object point into a stack: those pointers could
not be adjusted. [How goroutine stacks work](09-goroutine-stacks.md) covers
growth, shrinking and pointer adjustment in detail.

## Common misconceptions

- **"`new` and `&T{}` allocate on the heap."** Only if the result escapes.
- **"Returning a pointer is always more efficient than returning a struct."**
  For small structs, returning by value avoids an allocation. Measure for
  large ones.
- **"Escape analysis output is stable."** It changes between Go versions, as
  the 32-byte buffer in Go 1.25 shows. Re-check hot paths after upgrading.
- **"Avoid all heap allocations."** Only hot paths deserve this attention.
  Use a profiler (`go test -memprofile`, `pprof`) to find them.

## Check yourself

<details markdown="1">
<summary>1. Why does <code>return &amp;p</code> move <code>p</code> to the heap?</summary>

The stack frame is gone after the function returns, but the caller still holds
a pointer to `p`. It must live somewhere that outlives the frame.
</details>

<details markdown="1">
<summary>2. Why can passing a value to <code>fmt.Println</code> cause an allocation?</summary>

The parameter type is `...any`. Converting a non-pointer value to an interface
needs a pointer to a copy, and the compiler cannot prove `fmt` does not keep
it, so the copy escapes (the runtime avoids the allocation for some values,
such as small integers).
</details>

<details markdown="1">
<summary>3. <code>-m</code> says <code>make([]byte, n) does not escape</code>. Is it guaranteed to be on the stack?</summary>

No. The size is unknown at compile time. In Go 1.25 it uses a 32-byte stack
buffer if `n` fits, and the heap otherwise.
</details>

<details markdown="1">
<summary>4. How can inlining remove a heap allocation?</summary>

After inlining, the callee's code is part of the caller. If the caller does
not let the pointer escape, the value can live in the caller's frame.
</details>

## References

- [Go FAQ: How do I know whether a variable is allocated on the heap or the stack?](https://go.dev/doc/faq#stack_or_heap)
- [A Guide to the Go Garbage Collector: Eliminating heap allocations](https://go.dev/doc/gc-guide#Eliminating_heap_allocations)
- Go source: [`cmd/compile/internal/escape`](https://github.com/golang/go/tree/go1.25.0/src/cmd/compile/internal/escape) (package comment in `escape.go`)
- [Go 1.25 release notes: compiler](https://go.dev/doc/go1.25#compiler)
- [`testing.AllocsPerRun`](https://pkg.go.dev/testing#AllocsPerRun)
