---
title: Go internals explained visually
description: How the Go runtime works - scheduler, channels, slices, Swiss table maps, interfaces, escape analysis, GC, memory model and stacks.
---

# Go internals explained visually

How Go works under the hood, one mechanism per chapter: the goroutine
scheduler, channels, slices, maps, interfaces, escape analysis, the garbage
collector, the memory model, goroutine stacks, defer, panic and recover, and
timers and the network poller.
Each chapter has diagrams, a small runnable
Go 1.25 example with tests, common misconceptions, and questions to check
your understanding.

New here? Start with [How to read this guide](how-to-read.md).

Written for Go developers who already ship services and want an accurate
mental model of the runtime. Where a description is simplified, the chapter
says so.

## Chapters

1. [How the Go scheduler works](chapters/01-scheduler.md): G, M and P, run queues, work stealing, preemption
2. [How Go channels work](chapters/02-channels.md): `hchan`, buffering, close semantics, `select`
3. [Go slices explained](chapters/03-slices.md): the header, `append` growth, aliasing bugs
4. [How Go maps work](chapters/04-maps.md): Swiss tables since Go 1.24, random iteration order
5. [Go interfaces explained](chapters/05-interfaces.md): itabs, dynamic types, the nil interface trap
6. [Go escape analysis explained](chapters/06-escape-analysis.md): stack vs heap, `-gcflags=-m`
7. [How the Go garbage collector works](chapters/07-garbage-collector.md): tri-color marking, GOGC, GOMEMLIMIT
8. [The Go memory model explained](chapters/08-memory-model.md): happens-before, atomics, `-race`
9. [How goroutine stacks work](chapters/09-goroutine-stacks.md): growth by copying, pointer adjustment, shrinking
10. [How defer, panic and recover work](chapters/10-defer-panic-recover.md): open-coded defers, panic unwinding, recover rules
11. [How timers and the network poller work](chapters/11-timers-netpoller.md): timer heaps, Go 1.23 timer channels, the netpoller
12. [How Go generics are implemented](chapters/12-generics.md): GC shape stenciling, dictionaries, performance
13. [How sync.Mutex works](chapters/13-mutex.md): state word, spinning, starvation mode, semaphores
14. [How context cancellation works](chapters/14-context.md): the context tree, propagateCancel, timers, AfterFunc, Cause
15. [How sync.Once, WaitGroup and atomic work](chapters/15-sync-once-waitgroup-atomic.md): Once flag and mutex, WaitGroup state word, atomics, misuse
16. [How Go package initialization order works](chapters/16-package-init-order.md): package order, variable dependencies, init functions
17. [How Go profiling works](chapters/17-profiling.md): sampling rates, the five profiles, the pprof format
18. [How unsafe and zero-copy conversions work](chapters/18-unsafe-zero-copy.md): unsafe.Pointer rules, struct padding, zero-copy strings and slices
19. [How reflection works](chapters/19-reflection.md): type descriptors, settability, method calls, struct tags, json caching
20. [How strings and UTF-8 work](chapters/20-strings-utf8.md): string header, bytes vs runes, invalid UTF-8, Builder, conversions

## Running the examples

```sh
git clone https://github.com/invincible2511/go-internals-visual-guide.git
cd go-internals-visual-guide
go run ./examples/01-scheduler
go test ./...
```

Source, issues and corrections:
[github.com/invincible2511/go-internals-visual-guide](https://github.com/invincible2511/go-internals-visual-guide).
Text is licensed CC BY 4.0, code MIT.
