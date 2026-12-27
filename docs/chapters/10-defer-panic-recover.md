---
title: How defer, panic and recover work
description: How defer, panic and recover work - open-coded and record-based defers, how a panic runs deferred calls, recover rules, Goexit and fatal errors.
---

# How defer, panic and recover work: open-coded defers and panic unwinding

> [!TIP]
> **In one minute**
>
> - `defer` runs a call when the function returns, last in, first out. Its arguments are evaluated right away, at the `defer` line.
> - Since Go 1.14 most defers cost about as much as a direct call. A `defer` inside a loop is the expensive case: several times slower, with an allocation.
> - A panic runs the goroutine's deferred calls one by one. `recover` stops it only when called directly by a deferred function on that same goroutine.
> - So give each goroutine that may panic its own deferred `recover`, and remember that fatal errors and `os.Exit` (also `log.Fatal`) skip deferred calls.

`defer` schedules a call for when the surrounding function returns. `panic`
stops normal execution of a goroutine and runs its deferred calls on the way
up. `recover`, called from one of those deferred calls, stops the panic. The
language rules fit on one page of the spec. The runtime behind them explains
what a `defer` costs, why `recover` only works in one exact place, and which
failures no `recover` can stop.

Example code: [`examples/10-defer-panic-recover`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/10-defer-panic-recover)

## The rules

From the spec's sections on [defer statements](https://go.dev/ref/spec#Defer_statements)
and [handling panics](https://go.dev/ref/spec#Handling_panics):

- **The function value and arguments are evaluated when the `defer`
  statement runs.** Only the call is postponed. The compiler makes this
  literal: it rewrites `defer f(x, y)` into copies of `x` and `y` plus a
  closure with no arguments that calls `f` with the copies
  ([`normalizeGoDeferCall`](https://github.com/golang/go/blob/go1.25.0/src/cmd/compile/internal/typecheck/stmt.go#L208-L220)).
- **Deferred calls run in reverse order**, after a `return` statement has
  set the result parameters and before control goes back to the caller. A
  deferred closure can therefore read and change named results.
- **Deferred calls also run when the goroutine panics.** That is what makes
  `defer mu.Unlock()` and `defer f.Close()` safe.
- A deferred function value that is nil panics when it is called, not when
  the `defer` statement runs.

The first lines of the example show each rule:

```text
$ go run ./examples/10-defer-panic-recover
defers run last in, first out: [2 1 0]
nine defer statements, same order: [9 8 7 6 5 4 3 2 1]
deferred call saw x = 1; x was 2 at return
a deferred closure changed the named result: double(21) = 42
...
```

## Three ways to compile a defer statement

A goroutine keeps a linked list of pending deferred calls, `g._defer`, made of
[`_defer` records](https://github.com/golang/go/blob/go1.25.0/src/runtime/runtime2.go#L986-L997)
that hold the function to call and the stack pointer of the frame that
deferred it. Before Go 1.13 every `defer` allocated such a record. Today the
compiler picks one of three strategies, and most defers need no record at
all:

```mermaid
flowchart TD
    F["function containing defer statements"] --> Q{"can every defer be open-coded?<br/>no defer in a loop, at most 8 defers,<br/>return statements times defers at most 15,<br/>optimizing, not built with -race"}
    Q -- yes --> O["open-coded: store each deferred function in a stack slot<br/>and set its bit in deferBits. Every return checks<br/>the bits and calls the functions directly"]
    Q -- no --> L{"for each defer statement:<br/>can it run more than once per call?"}
    L -- "no" --> S["stack-allocated record:<br/>deferprocStack links a _defer that lives<br/>in the function's own frame"]
    L -- "yes, it is in a loop" --> H["heap-allocated record:<br/>deferproc takes a _defer from a per-P pool"]
```

The conditions come from the compiler:
[`walk/stmt.go`](https://github.com/golang/go/blob/go1.25.0/src/cmd/compile/internal/walk/stmt.go#L105-L121)
turns open coding off for a function with more than 8 defers
([`maxOpenDefers`](https://github.com/golang/go/blob/go1.25.0/src/cmd/compile/internal/walk/walk.go#L287))
or with a defer in a loop, and
[`ssagen/ssa.go`](https://github.com/golang/go/blob/go1.25.0/src/cmd/compile/internal/ssagen/ssa.go#L414-L449)
also turns it off without optimizations, under the race detector, when a
result parameter has moved to the heap, or when the number of return
statements times the number of defers is more than 15.

**Open-coded defers** (Go 1.14) treat a defer like an `if` at each exit. The
function gets one byte, `deferBits`, and one stack slot per defer statement.
Executing a `defer` stores the function in its slot and sets its bit. Each
return is followed by inline code that tests the bits from the last defer to
the first and calls each function that is set
([`openDeferExit`](https://github.com/golang/go/blob/go1.25.0/src/cmd/compile/internal/ssagen/ssa.go#L4575-L4579)).
A byte has 8 bits, hence the limit of 8, and a loop could set the same bit
many times, hence no loops. Nothing is pushed on the defer chain, so a panic
cannot find these defers by walking the list; instead the compiler emits
function metadata (funcdata) that says where `deferBits` and the slots sit in
the frame, and the panic code reads it
([comment in `panic.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L38-L49)).
The [design document](https://github.com/golang/proposal/blob/master/design/34481-opencoded-defers.md)
describes the trade: the normal return path gets as cheap as writing the
calls by hand, and the panic path does more work.

**Records** are the general mechanism. A defer statement that runs at most
once per call gets a `_defer` in the function's frame
([`deferprocStack`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L457-L492),
Go 1.13). One in a loop can run any number of times, so each execution needs
a record from
[`newdefer`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L494-L527),
which reuses records from a per-P pool, and
[`deferproc`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L270-L288)
links it in. At every exit of such a function the compiler calls
[`deferreturn`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L576-L591),
which pops and calls the records that belong to the returning frame.

The compiler reports its choice with `-gcflags=-d=defer`:

```text
$ go build -gcflags=-d=defer ./examples/10-defer-panic-recover
examples/10-defer-panic-recover/main.go:52:3: heap-allocated defer
examples/10-defer-panic-recover/main.go:62:2: stack-allocated defer
...                                            (eight more for nineDefers)
examples/10-defer-panic-recover/main.go:78:2: open-coded defer
...
examples/10-defer-panic-recover/main.go:171:2: open-coded defer
examples/10-defer-panic-recover/main.go:180:3: heap-allocated defer
```

Line 52 is a defer in a loop, lines 62 to 70 are the nine defers in
`nineDefers`, and lines 171 and 180 are the same `defer mu.Unlock()`, once on
its own and once inside a `for range 1` loop. The benchmarks compare those two
with a direct call:

```text
$ go test -run '^$' -bench . -benchmem -cpu 1 ./examples/10-defer-panic-recover
BenchmarkDirectCall        24.34 ns/op    0 B/op   0 allocs/op
BenchmarkOpenCodedDefer    26.98 ns/op    0 B/op   0 allocs/op
BenchmarkDeferRecord       80.20 ns/op   16 B/op   1 allocs/op
```

(Linux on amd64, Go 1.25.0, trimmed. Timings vary between runs and
machines.) The open-coded defer costs about what the direct call costs,
which is what the [Go 1.14 release notes](https://go.dev/doc/go1.14#runtime)
promised. The defer in a loop is several times slower. Its 16-byte allocation
is the closure that wraps `mu.Unlock()` (a function pointer and the receiver),
which has to live on the heap because the loop could create any number of
them; the `_defer` record itself comes from the pool.

## What a panic does

`panic(v)`, and a run-time error such as an index out of range, calls
[`gopanic`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L733-L804).
It creates a
[`_panic`](https://github.com/golang/go/blob/go1.25.0/src/runtime/runtime2.go#L999-L1033)
on its own stack, links it in front of `g._panic` (a goroutine can have more
than one panic in progress), and then runs deferred calls one at a time:

```mermaid
flowchart TD
    P["panic(v): gopanic links a new _panic into g._panic"] --> N{"next deferred call?<br/>open-coded bits of this frame,<br/>then records of this frame,<br/>then move to the caller's frame"}
    N -- found --> RUN["call it, on top of the panicking frames"]
    RUN --> R{"did it call recover?"}
    R -- no --> N
    R -- yes --> REC["recovery: drop the frames above the function<br/>that deferred it, run that function's remaining<br/>defers, return normally to its caller"]
    N -- "none left" --> DIE["print panic: v and the stack trace,<br/>exit with status 2"]
```

The search in the middle box is
[`nextDefer`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L850-L921)
and
[`nextFrame`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L923-L968):
pending open-coded defers are found through the funcdata and the `deferBits`
byte, and records are matched to a frame by their stack pointer.

The important detail is in the "call it" box. **The stack is not unwound
while deferred calls run.** Each deferred function is called by `gopanic`,
which sits on top of the function that panicked. That is why a stack trace
printed from a deferred function still shows where the panic happened. In
the crash output below, the deferred function `repanic.func1` is running on
top of `panic`, which is still on top of `repanic` at the line that panicked:

```text
goroutine 1 [running]:
main.repanic.func1()
	/src/examples/10-defer-panic-recover/main.go:207 +0x74
panic({0x4af540?, 0x4f3bc0?})
	/usr/local/go/src/runtime/panic.go:783 +0x132
main.repanic()
	/src/examples/10-defer-panic-recover/main.go:209 +0x3e
```

If no deferred call recovers, `gopanic` prints the panic values and the
stack of the panicking goroutine (every goroutine's with `GOTRACEBACK=all`),
and exits with status 2
([`fatalpanic`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L1298-L1340)).

## How recover stops a panic

[`gorecover`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L1003-L1017)
returns the panic value only if all of these hold, and nil otherwise:

- the goroutine is panicking (not running `Goexit`, see below);
- this panic has not been recovered already;
- the caller of `recover` is the deferred function that the panic is calling
  right now. The runtime checks this by comparing argument pointers: the one
  of the frame calling `recover` must equal the one the panic recorded for
  the deferred call.

The spec states the last rule as "recover was not called directly by a
deferred function". The example shows two ways to break it: calling
`recover` from a helper that the deferred function calls, and `defer
recover()`, where `recover` is the deferred function itself rather than
being called by one. In both, `recover` returns nil and the panic carries on
to the caller.

When `recover` does return the value, the deferred function finishes
normally and the panic code calls
[`recovery`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L1131-L1255).
It drops every frame between the panic and the function that deferred the
recovering call, and resumes that function at its `deferreturn` call, as if it
had just returned. Its remaining defers run, then it returns to its caller
with whatever its result parameters hold at that moment:

```mermaid
sequenceDiagram
    participant C as caller
    participant S as safeIndex
    participant RT as runtime
    C->>S: safeIndex(s, 5)
    S->>RT: s[5] is out of range: gopanic
    RT->>S: call the deferred func, on top of the panicking frames
    S->>S: recover() returns a runtime.Error, the closure sets err
    RT->>RT: recovery: drop the frames above safeIndex
    RT->>S: resume at safeIndex's deferreturn
    S-->>C: return 0, err
```

This is why the pattern needs a named result. The deferred closure sets
`err`, and since `safeIndex` "returns" from the recovery point, that value
is what the caller gets. With unnamed results the caller would get zero
values. Run-time errors implement
[`runtime.Error`](https://pkg.go.dev/runtime#Error), which `safeIndex` checks
so that it only swallows the failure it expects:

```text
recover turned a run-time panic into an error: safeIndex: runtime error: index out of range [5] with length 3
```

`net/http` uses the same mechanism: if a handler panics, the server
[recovers](https://pkg.go.dev/net/http#Handler), logs the stack and drops
that request's connection or HTTP/2 stream, and the rest of the server keeps
running.

## A panic inside a deferred call

A deferred function can panic while a panic is running it. The new panic is
linked in front of the old one and continues the search for deferred calls.
If one of them recovers, `recover` returns the newest value, and both panics
are over: the example's `nestedPanic` panics with `"first"`, a deferred call
panics with `"second"`, and the remaining deferred call recovers `second`.

A common case is re-panicking on purpose: recover, clean up or log, then
`panic(r)` with the same value. Since Go 1.25 the crash report prints such a
value once, marked `[recovered, repanicked]`, instead of twice
([Go 1.25 release notes](https://go.dev/doc/go1.25#change-to-unhandled-panic-output),
[`printpanics`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L653-L676)):

```text
$ go run ./examples/10-defer-panic-recover -crash=repanic
cleaning up after: boom
panic: boom [recovered, repanicked]
```

## panic(nil)

Before Go 1.21, `panic(nil)` made `recover` return nil, so a deferred
function could not tell "panicking with nil" from "not panicking". Since Go
1.21, `panic(nil)` panics with a
[`*runtime.PanicNilError`](https://pkg.go.dev/runtime#PanicNilError)
instead, and the spec guarantees that `recover` called directly by a deferred
function during a panic never returns nil
([Go 1.21 release notes](https://go.dev/doc/go1.21#language)). The old
behaviour comes back with `GODEBUG=panicnil=1`, which is the default for a
main module that declares Go 1.20 or earlier.

## runtime.Goexit

[`runtime.Goexit`](https://pkg.go.dev/runtime#Goexit) ends the calling
goroutine after running all of its deferred calls. It reuses the panic
machinery: it creates a `_panic` marked `goexit` and runs the same loop
([`Goexit`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L593-L619)).
`gorecover` checks that mark, so `recover` returns nil and cannot stop it.
The example's `goexitDemo` shows all three effects: the deferred call runs,
`recover` returns nil, and the code after `Goexit` never runs.

`t.Fatal` and `t.FailNow` in tests stop the test this way, which is why
[they must be called](https://pkg.go.dev/testing#T.FailNow) from the
goroutine running the test: called from another goroutine, they end that
goroutine, not the test.

## What recover cannot stop

```text
$ go run ./examples/10-defer-panic-recover -crash=goroutine
panic: worker failed

goroutine 19 [running]:
main.work(...)
...
exit status 2
$ go run ./examples/10-defer-panic-recover -crash=fatal
fatal error: sync: unlock of unlocked mutex
...
exit status 2
$ go run ./examples/10-defer-panic-recover -crash=exit
exit status 3
```

In each case a deferred function that calls `recover` or prints something is
waiting, and it never gets to run.

- **A panic on another goroutine.** A panic only runs the deferred calls of
  its own goroutine, and `recover` only sees panics of its own goroutine. If
  a panic reaches the top of any goroutine, the whole program exits. The
  `net/http` recovery covers the handler's goroutine only; a goroutine the
  handler starts needs its own deferred `recover` if it may panic.
- **Fatal errors.** The runtime reports some failures with `throw` or
  `fatal` instead of `panic`
  ([`panic.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go#L1085-L1118)):
  it prints `fatal error:` and exits without running deferred calls.
  Examples are stack overflow (see
  [How goroutine stacks work](09-goroutine-stacks.md#the-limit-and-what-happens-when-you-hit-it)),
  concurrent map writes (see [How Go maps work](04-maps.md#concurrency)),
  "all goroutines are asleep - deadlock!", running out of memory, and
  unlocking an unlocked `sync.Mutex`
  ([`internal/sync/mutex.go`](https://github.com/golang/go/blob/go1.25.0/src/internal/sync/mutex.go#L202-L205)).
  The deadlock check stays quiet while any timer is pending
  ([`checkdead`](https://github.com/golang/go/blob/go1.25.0/src/runtime/proc.go#L6184-L6189))
  or a thread is waiting in the network poller, because either could still
  wake a goroutine; see
  [How timers and the network poller work](11-timers-netpoller.md).
- **`os.Exit`.** It ends the process at once and
  ["deferred functions are not run"](https://pkg.go.dev/os#Exit). `log.Fatal`
  calls `os.Exit`, so a `log.Fatal` in `main` skips every pending defer,
  including ones that flush buffers or remove temporary files.

## Simplifications in this chapter

- The panic diagram follows one panic. When panics nest, `recovery` also
  discards every older panic whose frames it drops, and it never jumps past a
  `Goexit` in progress: if a recovered panic would skip one, the `Goexit`
  continues instead.
- A `defer` inside the body of a range-over-func loop (Go 1.23) belongs to
  the enclosing function, which the runtime handles with
  `deferrangefunc` and `deferprocat`. Such functions do not get open-coded
  defers; the details are left out.
- Run-time errors raised by the hardware, such as a nil pointer dereference,
  arrive as a signal that the runtime turns into a normal panic
  (`sigpanic`). That path is not shown.
- How `recovery` restores registers, and how `deferreturn` picks up pending
  open-coded defers after a recovery, is omitted.

## Common misconceptions

- **"`defer` is slow; avoid it in hot code."** Since Go 1.14 most defers are
  open-coded and cost about as much as calling the function directly. A
  defer inside a loop is the expensive case.
- **"A deferred call sees the latest value of its arguments."** Arguments
  are evaluated at the `defer` statement. A deferred closure, on the other
  hand, reads variables when it runs.
- **"A deferred call runs at the end of the block or loop iteration."** It
  runs when the function returns. `defer f.Close()` in a loop keeps every file
  open until the function ends.
- **"`recover()` anywhere in the call stack catches a panic."** Only when
  called directly by a deferred function, on the panicking goroutine. Calls
  through a helper, and `defer recover()`, return nil.
- **"A deferred `recover` in `main` protects the whole program."** It
  protects the main goroutine only.
- **"`recover` catches every crash."** Fatal errors and `os.Exit` skip
  deferred calls entirely.
- **"A panic unwinds the stack, then runs the deferred calls."** Deferred
  calls run on top of the panicking frames; the stack is only cut back when a
  deferred call recovers.

## Check yourself

<details markdown="1">
<summary>1. Why can the compiler not open-code a defer statement that sits in a loop?</summary>

An open-coded defer has one bit in `deferBits` and one stack slot, so it can
remember one pending call. A defer in a loop can execute any number of times
in one call of the function, and every execution must run later. Those need
a list of records, and the records must be allocated at run time.
</details>

<details markdown="1">
<summary>2. Why does <code>defer recover()</code> not stop a panic, while <code>defer func() { recover() }()</code> does?</summary>

`recover` only returns the panic value when it is called directly by a
deferred function. In `defer func() { recover() }()` the closure is the
deferred function and it calls `recover`. In `defer recover()`, `recover` is
the deferred function, so no deferred function calls it, and it returns nil.
</details>

<details markdown="1">
<summary>3. A function has an unnamed <code>error</code> result and a deferred function that recovers. What does the caller get after a panic?</summary>

The zero values: a nil error. After recovery the function returns with the
current values of its result parameters, and a deferred closure can only set
them if they are named. Use `(err error)` and assign `err` in the deferred
function.
</details>

<details markdown="1">
<summary>4. An HTTP handler starts <code>go sendEmail()</code>, and <code>sendEmail</code> panics. The server recovers handler panics. What happens?</summary>

The process exits. The server's `recover` runs in the handler's goroutine
and cannot see a panic on another goroutine. `sendEmail`'s goroutine has no
deferred `recover`, so its panic reaches the top of that goroutine and ends
the program.
</details>

## References

- The Go spec: [Defer statements](https://go.dev/ref/spec#Defer_statements), [Handling panics](https://go.dev/ref/spec#Handling_panics), [Run-time panics](https://go.dev/ref/spec#Run_time_panics)
- Go source: [`runtime/panic.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/panic.go) (`deferproc`, `deferprocStack`, `deferreturn`, `gopanic`, `gorecover`, `recovery`, `Goexit`), [`runtime/runtime2.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/runtime2.go) (`_defer`, `_panic`), [`cmd/compile/internal/ssagen/ssa.go`](https://github.com/golang/go/blob/go1.25.0/src/cmd/compile/internal/ssagen/ssa.go) (open-coded defers)
- [Open-coded defers design document](https://github.com/golang/proposal/blob/master/design/34481-opencoded-defers.md)
- Andrew Gerrand, [Defer, Panic, and Recover](https://go.dev/blog/defer-panic-and-recover) (Go blog)
- [Go 1.13 release notes: runtime](https://go.dev/doc/go1.13#runtime), [Go 1.14 release notes: runtime](https://go.dev/doc/go1.14#runtime), [Go 1.21 release notes: language](https://go.dev/doc/go1.21#language), [Go 1.25 release notes: unhandled panic output](https://go.dev/doc/go1.25#change-to-unhandled-panic-output)
- Package docs: [`runtime.Goexit`](https://pkg.go.dev/runtime#Goexit), [`runtime.Error`](https://pkg.go.dev/runtime#Error), [`runtime.PanicNilError`](https://pkg.go.dev/runtime#PanicNilError), [`os.Exit`](https://pkg.go.dev/os#Exit), [`net/http.Handler`](https://pkg.go.dev/net/http#Handler), [`testing.T.FailNow`](https://pkg.go.dev/testing#T.FailNow)
