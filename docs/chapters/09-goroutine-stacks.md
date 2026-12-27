---
title: How goroutine stacks work
description: How goroutine stacks work - small starting stacks, growth by copying, pointer adjustment, shrinking during GC and the stack limit, with diagrams.
---

# How goroutine stacks work: growth by copying and shrinking

> [!TIP]
> **In one minute**
>
> - Each goroutine starts with a small stack of a few kilobytes (2 KiB on Linux and macOS), so a program can run hundreds of thousands of them.
> - When a stack runs out, the runtime copies it to a block twice the size and fixes every pointer into it. Doubling keeps the total copying small.
> - The garbage collector halves a stack that uses less than a quarter of its space, at most once per cycle, so idle goroutines give memory back.
> - So never keep a stack address in a `uintptr`: it is not updated when the stack moves. And a stack overflow is fatal; `recover` cannot catch it.

Every goroutine has its own stack. An operating system thread usually gets a
fixed-size stack, reserved when the thread is created. A goroutine starts with
a few kilobytes and the runtime moves it to a bigger block when it runs out,
and to a smaller one when most of it sits unused. This is a large part of why
a program can run hundreds of thousands of goroutines.

Example code: [`examples/09-goroutine-stacks`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/09-goroutine-stacks)

## How small a new stack is

In [`runtime/stack.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/stack.go#L69-L87):

- `stackMin` is 2048 bytes: the minimum stack used by Go code.
- `stackSystem` adds room for OS-specific needs such as signal handling on
  platforms that do not use a separate signal stack: 4096 bytes on Windows,
  512 on Plan 9, 1024 on iOS on arm64, 0 elsewhere.
- The sum is rounded up to a power of two (`fixedStack`). That gives 2 KiB on
  Linux and macOS and 8 KiB on Windows.

Go 1.4 lowered the default starting size from 8 KiB to 2 KiB, which only
made sense once growing a stack had become cheap
([Go 1.4 release notes](https://go.dev/doc/go1.4#runtime)).

Since Go 1.19 the starting size can also be larger. When marking finishes in
each GC cycle, the runtime computes the average stack space used by the
goroutines it scanned, and new goroutines start with that average, plus the
guard area, rounded up to a power of two ([`gcComputeStartingStackSize`](https://github.com/golang/go/blob/go1.25.0/src/runtime/stack.go#L1364-L1408)).
It is on by default and can be turned off with `GODEBUG=adaptivestackstart=0`
([`runtime1.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/runtime1.go#L409)).
The current value is exposed as the `/gc/stack/starting-size:bytes` metric in
[`runtime/metrics`](https://pkg.go.dev/runtime/metrics).

## How a stack grows

Most functions start with a short check that the compiler inserts: compare
the stack pointer with a limit stored in the goroutine (`stackguard0`), which
sits a little above the bottom of the stack. If the new frame would go below
it, the function calls `morestack` instead of running its body. The comment
at the [top of `stack.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/stack.go#L18-L62)
shows the instruction sequences.

`morestack` switches to the thread's own system stack and calls
[`newstack`](https://github.com/golang/go/blob/go1.25.0/src/runtime/stack.go#L1015),
which does the work:

```mermaid
flowchart TD
    A["function prologue: SP - frame size below stackguard0?"] -- no --> RUN["run the function body"]
    A -- yes --> MS["morestack: switch to the system stack"]
    MS --> NS["newstack: new size = 2 x old size<br/>(more if the frame needs it)"]
    NS --> LIM{"new size > max stack size?"}
    LIM -- yes --> FATAL["fatal error: stack overflow"]
    LIM -- no --> CP["copystack: allocate the new stack,<br/>copy the used part, adjust pointers"]
    CP --> FREE["free the old stack"]
    FREE --> RETRY["resume the function: the check passes now"]
    RETRY --> RUN
```

The size [doubles](https://github.com/golang/go/blob/go1.25.0/src/runtime/stack.go#L1129-L1143),
so a goroutine that ends up needing N bytes of stack is copied only about
log2(N / starting size) times, and the total copying is proportional to N.

This replaced the "segmented stacks" of Go 1.2 and earlier, where a goroutine
that ran out got a new, separate segment linked to the old one. A function
call in a loop that happened to sit at a segment boundary allocated and freed
a segment on every iteration, the "hot split" problem. Go 1.3 switched to
contiguous stacks that are copied instead
([Go 1.3 release notes](https://go.dev/doc/go1.3#stacks),
[design document](https://go.dev/s/contigstacks)).

## Moving a stack means fixing pointers into it

Copying is the easy part. The hard part is that the old stack may contain
pointers to its own variables: `p := &x` where `x` is a local, or a pointer
passed down to a callee. After the copy, those pointers still hold old
addresses.

[`copystack`](https://github.com/golang/go/blob/go1.25.0/src/runtime/stack.go#L899-L993)
computes `delta`, the distance between the old and new stacks. It then walks
every frame on the new stack and uses the compiler's pointer maps to find
each word that holds a pointer. Any pointer that falls inside the old stack
gets `delta` added to it. A few runtime structures that can point into the
stack (deferred calls, panics, a channel operation in progress) are adjusted
the same way.

```mermaid
flowchart LR
    subgraph OLD["old stack, 8 KiB (freed after the copy)"]
        direction TB
        OX["x = 0"]
        OP["p = address of x (old)"]
    end
    subgraph NEW["new stack, 16 KiB"]
        direction TB
        NX["x = 0"]
        NP["p = address of x (old) + delta"]
    end
    OX -- "memmove" --> NX
    OP -- "memmove, then pointer adjusted" --> NP
    NP --> NX
```

This only works because of two rules:

- **The runtime knows exactly which stack words are pointers.** The compiler
  emits pointer maps for every function, and Go does not let you hide a
  pointer in an integer and expect it to follow the object. A `uintptr` that
  holds an address is just a number and is not updated; the
  [`unsafe.Pointer` rules](https://pkg.go.dev/unsafe#Pointer) say the same
  for objects the GC moves.
- **Nothing outside the stack points into it.** The runtime only walks the
  stack itself and its own few structures; it does not search the heap or
  globals for pointers to adjust. Escape analysis guarantees this: one of its
  two invariants is that "pointers to stack objects cannot be stored in the
  heap" ([`escape.go`](https://github.com/golang/go/blob/go1.25.0/src/cmd/compile/internal/escape/escape.go#L25-L29)).
  If a variable's address might be stored on the heap, the variable is put on
  the heap instead. See [Go escape analysis explained](06-escape-analysis.md).

The example makes the move visible. A goroutine stores a local `probe` and
passes a pointer to it down 100,000 recursive calls. At every level it
compares the pointer's current address with the last address it saw, which
it keeps as a `uintptr`. Each difference is one copy:

```text
$ go run ./examples/09-goroutine-stacks
new goroutines start with a 2048-byte stack (/gc/stack/starting-size:bytes)
growth: 100000 nested calls copied the stack 11 times; x moved 0xc00004afa8 -> 0xc0008dffa8 and still holds 42
shrink: after runtime.GC, an idle goroutine's stack moved 0xc0008dff98 -> 0xc0003fff98
```

(Linux, Go 1.25.0. On Windows the starting size is 8 KiB and the same run
reports 9 copies. Addresses differ on every run.) Eleven doublings from
2 KiB is 4 MiB, enough for 100,000 small frames. The write `p.x = 42` at the
deepest level uses a pointer created before any of the copies, and it still
reaches the variable.

## How a stack shrinks

A goroutine that once recursed deeply and now idles would otherwise keep its
big stack forever. The garbage collector looks at this when it scans each
goroutine's stack
([`scanstack`](https://github.com/golang/go/blob/go1.25.0/src/runtime/mgcmark.go#L890-L902)):

```mermaid
flowchart TD
    S["GC scans a goroutine's stack"] --> SAFE{"safe to move now?<br/>(not in a syscall, not stopped<br/>at an async preemption point)"}
    SAFE -- no --> LATER["set preemptShrink:<br/>try at the next synchronous safe point"]
    SAFE -- yes --> HALF{"half the size still at least<br/>the minimum stack?"}
    HALF -- no --> KEEP["keep the stack"]
    HALF -- yes --> USED{"using less than a quarter<br/>of the stack?"}
    USED -- no --> KEEP
    USED -- yes --> COPY["copystack to a stack half the size"]
```

From [`shrinkstack`](https://github.com/golang/go/blob/go1.25.0/src/runtime/stack.go#L1235-L1290)
and [`isShrinkStackSafe`](https://github.com/golang/go/blob/go1.25.0/src/runtime/stack.go#L1197-L1229):

- The stack is halved at most once per GC cycle, so a 4 MiB stack that is
  almost empty takes several cycles to get small.
- It never goes below the minimum stack size.
- The quarter rule leaves headroom, so a goroutine that hovers around one
  depth does not grow and shrink on every cycle.
- Shrinking is a copy, with the same pointer adjustment as growth. It is only
  done where the runtime has precise pointer maps for every frame. A
  goroutine stopped by asynchronous preemption, or in a system call, is not
  shrunk at that moment.

In the example, a goroutine recurses 100,000 calls deep, returns to the top,
and blocks on a channel. After `runtime.GC()` the address of its local
variable has changed: the stack was copied to a smaller block. The
`GODEBUG=gcshrinkstackoff=1` setting turns shrinking off; with it, the
example's shrink test fails.

When a goroutine exits, its stack is kept with the dead goroutine for reuse
only if it is the current starting size; other sizes are freed
([`gfput`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go#L5306-L5323)).

## The limit, and what happens when you hit it

A stack cannot grow forever. The maximum is 1 GB on 64-bit systems and 250 MB
on 32-bit systems (decimal units, set in
[`proc.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go#L155-L161)).
[`debug.SetMaxStack`](https://pkg.go.dev/runtime/debug#SetMaxStack) changes
it.

Exceeding it is not a panic. `newstack` prints the limit and calls `throw`,
which ends the program with a fatal error that `recover` cannot catch
([`stack.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/stack.go#L1152-L1160)):

```text
$ go run ./examples/09-goroutine-stacks -overflow
runtime: goroutine stack exceeds 1048576-byte limit
runtime: sp=0xc000261390 stack=[0xc000260000, 0xc000360000]
fatal error: stack overflow
```

The example lowers the limit to 1 MiB so this happens quickly. Its test runs
the overflow in a child process, checks for this output, and checks that the
deferred `recover` never ran. The other failures that `recover` cannot stop
are covered in
[How defer, panic and recover work](10-defer-panic-recover.md#what-recover-cannot-stop).

## Simplifications in this chapter

- The prologue check is shown as one comparison. Small frames, large frames
  and very large frames use different sequences, and on amd64 a leaf function
  with a small frame skips the check entirely
  ([`obj6.go`](https://github.com/golang/go/blob/go1.25.0/src/cmd/internal/obj/x86/obj6.go#L647-L671));
  the guard area at the bottom of the stack leaves room for such functions.
- The same check is how cooperative preemption works: the runtime sets
  `stackguard0` to a value that makes every check fail, and `newstack` then
  preempts instead of growing. See
  [How the Go scheduler works](01-scheduler.md#preemption).
- Where stacks come from is omitted. Small stacks come from per-P caches and
  a global pool by size; large ones come from a separate pool or straight
  from the heap's page allocator (`stackalloc` in `stack.go`).
- Adjusting a goroutine that is blocked in a channel operation needs extra
  synchronization with other goroutines that may be writing into its stack
  (`syncadjustsudogs`). That detail is left out.
- Goroutine stacks are used for Go code. The runtime's own work, and cgo
  calls, run on a separate, fixed-size system stack per thread.

## Common misconceptions

- **"Every goroutine starts with exactly 2 KiB."** The minimum is 2 KiB plus
  an OS-specific amount, rounded up to a power of two (8 KiB on Windows), and
  since Go 1.19 the starting size follows the average stack use seen by the
  GC.
- **"Go uses segmented stacks."** It did until Go 1.2. Since Go 1.3 a stack
  is one contiguous block that is copied to grow or shrink.
- **"A stack overflow is a panic, so `recover` handles it."** It is a fatal
  error. The program exits, deferred functions do not run, and `recover`
  never sees it. Use `debug.SetMaxStack` to make runaway recursion fail
  sooner, not to catch it.
- **"Once a stack has grown, the memory is gone until the goroutine exits."**
  The GC halves stacks that use less than a quarter of their size.
- **"An address taken with `unsafe` stays valid while the variable is in
  scope."** A pointer is adjusted when the stack moves; a `uintptr` copy of
  that pointer is not, and silently points into freed memory.

## Check yourself

<details markdown="1">
<summary>1. Why can the runtime move a goroutine stack, but C programs cannot move a thread stack?</summary>

The Go compiler records which stack words hold pointers at every point where
the stack can move, and the language forbids hiding pointers from it. Escape
analysis also guarantees that nothing outside the stack points into it. So
the runtime can find and fix every pointer into the stack. A C runtime has
neither guarantee.
</details>

<details markdown="1">
<summary>2. A goroutine on Linux recurses until it uses 1 MiB of stack, starting from 2 KiB. About how many times is its stack copied?</summary>

About 9: 2 KiB doubled nine times is 1 MiB. Each copy moves at most the old
size, so all the copies together move less than 1 MiB: the cost is
proportional to the final size, not to the number of calls.
</details>

<details markdown="1">
<summary>3. Why does <code>return &amp;x</code> force <code>x</code> onto the heap, given that the runtime can fix pointers when a stack moves?</summary>

Two reasons. The frame is gone after the return, so the pointer would refer
to dead memory. And the runtime only adjusts pointers that are on the stack
itself; a pointer held by the caller in the heap or a global would never be
fixed. Escape analysis keeps all pointers to stack variables on the stack.
</details>

<details markdown="1">
<summary>4. A server goroutine handles one request with deep recursion, then waits for the next request for hours. What happens to its stack?</summary>

At each GC cycle where it is using less than a quarter of its stack, the
stack is copied to one half the size, until it reaches the minimum or the
quarter rule stops it. It does not shrink between GC cycles.
</details>

## References

- Go source: [`runtime/stack.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/stack.go) (layout comment, `newstack`, `copystack`, `shrinkstack`, `gcComputeStartingStackSize`), [`runtime/mgcmark.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/mgcmark.go) (`scanstack`), [`runtime/proc.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go) (maximum stack size, `gfput`, `gfget`)
- [Contiguous stacks design document](https://go.dev/s/contigstacks)
- [Go 1.3 release notes: stacks](https://go.dev/doc/go1.3#stacks), [Go 1.4 release notes: runtime](https://go.dev/doc/go1.4#runtime), [Go 1.19 release notes: runtime](https://go.dev/doc/go1.19#runtime)
- [`runtime/debug.SetMaxStack`](https://pkg.go.dev/runtime/debug#SetMaxStack) and [`runtime/metrics`](https://pkg.go.dev/runtime/metrics)
- [`unsafe.Pointer`](https://pkg.go.dev/unsafe#Pointer) (why a `uintptr` does not follow a moved object)
- Escape analysis invariants: [`cmd/compile/internal/escape/escape.go`](https://github.com/golang/go/blob/go1.25.0/src/cmd/compile/internal/escape/escape.go)
