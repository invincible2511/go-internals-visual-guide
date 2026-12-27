---
title: How to read this guide
description: Who this Go internals guide is for, how each chapter is laid out, and reading paths for the big picture, performance, concurrency or a single hour.
---

# How to read this guide

This guide is for Go developers who already write real programs and want to
know what the runtime does with their code. You should be comfortable with
everyday Go: functions, structs, slices, maps, goroutines and channels. You do
not need to know any assembly or have read the runtime source.

## How each chapter works

Every chapter explains one mechanism, and they all follow the same layout, so
after the first one you know where to look.

- **In one minute.** A short box at the top with the core idea and what it
  means for your code. If you read nothing else, read this.
- **A short introduction** that says what the chapter covers and why it
  matters.
- **Example code.** A link to a small, runnable Go 1.25 program with tests.
  Most chapters show its real output and explain where each line comes
  from.
- **Diagrams.** Every chapter has at least one, so you can see the mechanism
  before you read the details.
- **Simplifications in this chapter.** Most chapters say plainly what they
  left out or condensed, so you know where the full story is longer.
- **Common misconceptions.** Things many Go developers believe that are not
  quite true, each with a one or two sentence correction. Some chapters also
  list common mistakes.
- **Check yourself.** Four questions. The answers are hidden until you click
  a question.
- **References.** Links to the Go spec, the runtime source at Go 1.25.0, the
  Go blog and release notes, so you can check the details yourself.

A chapter takes roughly 5 to 15 minutes to read. Most are near the short end;
the chapters on defer and panic, and on timers and the network poller, are
the longest. Running the example and trying the questions adds a few minutes
more.

## Reading paths

Reading chapters 1 to 20 in order is always fine. Later chapters link back to
earlier ones where they build on them. If you have a specific goal, one of
these paths gets you there faster.

### New to Go internals: the big picture

1. [How the Go scheduler works](chapters/01-scheduler.md): goroutines, threads and processors; several later chapters build on it.
2. [How Go channels work](chapters/02-channels.md): what a channel really is, and when it blocks or panics.
3. [Go slices explained](chapters/03-slices.md): the header behind every slice and the aliasing bug it causes.
4. [Go interfaces explained](chapters/05-interfaces.md): the two words of an interface and the nil error trap.
5. [Go escape analysis explained](chapters/06-escape-analysis.md): why some values land on the heap.
6. [How the Go garbage collector works](chapters/07-garbage-collector.md): what happens to those heap values, and what GOGC and GOMEMLIMIT do.
7. [The Go memory model explained](chapters/08-memory-model.md): when one goroutine is guaranteed to see another's writes.

### Chasing performance or memory problems

1. [How Go profiling works](chapters/17-profiling.md): measure first, and learn which profile answers which question.
2. [Go escape analysis explained](chapters/06-escape-analysis.md): where allocations come from and how to see them.
3. [Go slices explained](chapters/03-slices.md): growth, preallocation, and small slices that keep big arrays alive.
4. [How Go maps work](chapters/04-maps.md): size hints, and why deleting entries does not shrink a map.
5. [How strings and UTF-8 work](chapters/20-strings-utf8.md): concatenation cost and `strings.Builder`.
6. [How the Go garbage collector works](chapters/07-garbage-collector.md): what allocations cost later, and how to tune GOGC and GOMEMLIMIT.
7. [How goroutine stacks work](chapters/09-goroutine-stacks.md): stack growth and shrinking; it builds on escape analysis.
8. [How Go generics are implemented](chapters/12-generics.md): when generic code is as fast as hand-written code, and when it is not.
9. [How unsafe and zero-copy conversions work](chapters/18-unsafe-zero-copy.md): last, because it is a last resort once a profile shows a copy matters.

### Debugging concurrency

1. [How the Go scheduler works](chapters/01-scheduler.md): how goroutines are parked and woken; later chapters refer back to it.
2. [How Go channels work](chapters/02-channels.md): blocking, closing and `select`.
3. [The Go memory model explained](chapters/08-memory-model.md): data races and the race detector.
4. [How sync.Mutex works](chapters/13-mutex.md): spinning, fairness, and the `RWMutex` deadlock.
5. [How sync.Once, WaitGroup and atomic work](chapters/15-sync-once-waitgroup-atomic.md): builds on the mutex and memory model chapters, and lists common misuse.
6. [How timers and the network poller work](chapters/11-timers-netpoller.md): what goroutines in `[sleep]` or `[IO wait]` are doing.
7. [How context cancellation works](chapters/14-context.md): cancellation trees and leaks; it uses the timers from the previous chapter.
8. [How defer, panic and recover work](chapters/10-defer-panic-recover.md): why a panic in one goroutine can end the whole program.
9. [How Go profiling works](chapters/17-profiling.md): goroutine, block and mutex profiles for finding leaks and contention.

### Only have an hour

First skim the In one minute box of every chapter. That takes about ten
minutes and gives you a map of the whole guide. Then read these five, which
cover the surprises Go developers hit most often. Together they take about
half an hour, which leaves time to run an example or two.

1. [Go slices explained](chapters/03-slices.md): the `append` that changes another slice.
2. [Go interfaces explained](chapters/05-interfaces.md): the nil error that is not nil.
3. [How Go channels work](chapters/02-channels.md): what blocks, what panics, and how `select` chooses.
4. [The Go memory model explained](chapters/08-memory-model.md): why "it worked when I ran it" is not proof.
5. [How the Go garbage collector works](chapters/07-garbage-collector.md): the two settings that decide your memory use.

## Tips for a good session

- **One chapter per sitting.** Each one covers a single mechanism, and one
  idea that sticks beats three that blur together.
- **Start with the In one minute box.** It tells you what to watch for, so
  the details have somewhere to land.
- **Run the example.** Change a number, break something on purpose, and see
  what the output does. That is where the chapter starts to feel real.
- **Try Check yourself before opening the answers.** Even a wrong guess makes
  the answer easier to remember.
- **Watch the check marks.** On the website, a chapter gets a check mark in
  the sidebar once you scroll to its end, so you can see how far you have come.
