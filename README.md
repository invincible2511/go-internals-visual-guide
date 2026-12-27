# Go internals explained visually: how the Go runtime works

How Go works under the hood: the goroutine scheduler, channels, slices, maps
(Swiss tables), interfaces, escape analysis, the garbage collector, the
memory model, goroutine stacks, defer, panic and recover, and timers and the
network poller, explained with diagrams and small runnable Go 1.25 examples.

Read it as a website: https://invincible2511.github.io/go-internals-visual-guide/

## Who this is for

Go developers who already write services and want an accurate mental model of
what the runtime does with their code: why a goroutine is cheap, why an
`append` changed another slice, why a nil error is not nil, why a value ended
up on the heap, and how to reason about GC settings and data races.

It is not an interview question list. Each chapter explains one mechanism,
shows it in a diagram, and proves it with code you can run and change.

## Chapters

New here? Start with [How to read this guide](docs/how-to-read.md).

| # | Chapter | What it covers |
|---|---|---|
| 1 | [How the Go scheduler works](docs/chapters/01-scheduler.md) | G, M and P, run queues, work stealing, syscalls, preemption, GOMAXPROCS in Go 1.25 |
| 2 | [How Go channels work](docs/chapters/02-channels.md) | `hchan`, buffered vs unbuffered, send/receive/close rules, how `select` chooses |
| 3 | [Go slices explained](docs/chapters/03-slices.md) | The slice header, `append` growth, aliasing bugs and how to avoid them |
| 4 | [How Go maps work](docs/chapters/04-maps.md) | The Swiss table design used since Go 1.24, growth, random iteration order |
| 5 | [Go interfaces explained](docs/chapters/05-interfaces.md) | `iface`/`eface`, itabs, dynamic type and value, the nil interface trap |
| 6 | [Go escape analysis explained](docs/chapters/06-escape-analysis.md) | Stack vs heap, reading `-gcflags=-m`, measuring allocations |
| 7 | [How the Go garbage collector works](docs/chapters/07-garbage-collector.md) | Tri-color mark and sweep, write barrier, GOGC, GOMEMLIMIT |
| 8 | [The Go memory model explained](docs/chapters/08-memory-model.md) | Happens-before, channels, mutexes and atomics, data races, `-race` |
| 9 | [How goroutine stacks work](docs/chapters/09-goroutine-stacks.md) | Starting size, growth by copying, pointer adjustment, shrinking during GC, the stack limit |
| 10 | [How defer, panic and recover work](docs/chapters/10-defer-panic-recover.md) | Open-coded and record-based defers, how a panic runs deferred calls, recover rules, Goexit, fatal errors |
| 11 | [How timers and the network poller work](docs/chapters/11-timers-netpoller.md) | Per-P timer heaps, `time.Sleep`, Go 1.23 timer channels, the netpoller, read deadlines, what still blocks a thread |
| 12 | [How Go generics are implemented](docs/chapters/12-generics.md) | GC shape stenciling, dictionaries, what is shared and what is not, performance implications |
| 13 | [How sync.Mutex works](docs/chapters/13-mutex.md) | The state word, CAS fast path, spinning, normal and starvation mode, semaphore parking, RWMutex in brief |
| 14 | [How context cancellation works](docs/chapters/14-context.md) | The context tree, cancelCtx children map, propagateCancel, lazy Done channel, deadline timers, AfterFunc, Cause, common leaks |
| 15 | [How sync.Once, WaitGroup and atomic work](docs/chapters/15-sync-once-waitgroup-atomic.md) | Once as atomic flag plus mutex, WaitGroup state word and semaphore, atomic types, memory-model guarantees, common misuse |
| 16 | [How Go package initialization order works](docs/chapters/16-package-init-order.md) | Package dependency order, variable initialization by dependency, init functions, the Go 1.21 order spec |
| 17 | [How Go profiling works](docs/chapters/17-profiling.md) | CPU sampling at 100 Hz, heap, block and mutex rates, goroutine profile, the pprof format |
| 18 | [How unsafe and zero-copy conversions work](docs/chapters/18-unsafe-zero-copy.md) | The six valid unsafe.Pointer patterns, uintptr and the GC, Sizeof and padding, unsafe.String and Slice, compiler-avoided copies |
| 19 | [How reflection works](docs/chapters/19-reflection.md) | reflect.Type and the type descriptor, Value flags, settability, method calls, struct tags, cost, encoding/json caching |
| 20 | [How strings and UTF-8 work](docs/chapters/20-strings-utf8.md) | The string header, substring sharing, bytes vs runes, U+FFFD, concatenation cost, strings.Builder copy check, conversions |

Every chapter has at least one diagram, a runnable example, a "Common
misconceptions" section, "Check yourself" questions with answers, and links
to authoritative sources (the Go spec, the memory model, runtime source
comments, the Go blog and the GC guide). Where a description is simplified,
the chapter says so.

## Running the examples

Requires Go 1.25 or later.

```sh
git clone https://github.com/invincible2511/go-internals-visual-guide.git
cd go-internals-visual-guide

go run ./examples/01-scheduler     # or cd into any example and run: go run .
go test ./...                      # every example has tests
go test -bench . -benchmem ./examples/03-slices
go build -gcflags=-m ./examples/06-escape-analysis
```

The race detector demo is excluded from normal runs by a build tag. It is
expected to fail:

```sh
go test -race -tags racedemo -run Racy ./examples/08-memory-model
```

Outputs shown in the chapters come from Go 1.25.0. Numbers such as timings,
GC cycle counts and goroutine stack sizes depend on the machine and OS.

## Building the site locally

The site is built with [Astro Starlight](https://starlight.astro.build/) from
the same Markdown files in `docs/`. It needs Node.js 22.23 or later.

```sh
cd website
npm ci
npx playwright install chromium   # draws the diagrams at build time
npm run dev                       # http://localhost:4321/go-internals-visual-guide/
npm run build                     # what CI runs; also checks every link
```

## Repository layout

```text
docs/index.md              site home page
docs/chapters/NN-*.md      the chapters (single source for GitHub and the site)
examples/NN-*/             one runnable program per chapter, with tests
website/                   the Astro site that publishes docs/
.github/workflows/         CI (vet, test, race) and site deployment
```

## Contributing

Corrections are the most valuable contribution. If something is wrong,
outdated for the current Go release, or misleading, please open an issue with
a source (spec section, runtime source line, or a reproducible program). See
[CONTRIBUTING.md](CONTRIBUTING.md).

## License

- Text (chapters, README): [CC BY 4.0](LICENSE-TEXT)
- Code (examples, configuration): [MIT](LICENSE-CODE)
- Go gopher on the website: designed by [Renee French](https://go.dev/blog/gopher), vector by [Takuya Ueda](https://github.com/golang-samples/gopher-vector), [CC BY 3.0](https://creativecommons.org/licenses/by/3.0/)

Short excerpts of Go runtime source are quoted under their original BSD
license with links to the source.
