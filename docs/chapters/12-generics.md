---
title: How Go generics are implemented
description: GC shape stenciling in the Go compiler - one compiled body per GC shape, dictionaries for type arguments, and what that means for performance.
---

# How Go generics are implemented: one body per shape, plus a dictionary

> [!TIP]
> **In one minute**
>
> - Go compiles a generic function once per GC shape, not per type: types with the same underlying type share one body, and all pointer types share one.
> - A hidden dictionary argument, one per list of type arguments, supplies what the shared body cannot know, such as the real type and its methods.
> - For numbers and other non-pointer types, the generic code compiles to plain instructions, like hand-written code. Method calls on pointer type arguments go through the dictionary and cannot be inlined, so they can be slower.
> - So `int` and `MyInt` share code but `int` and `int64` do not. If a generic hot loop worries you, benchmark it before changing your design.

A generic function such as `func Max[T cmp.Ordered](a, b T) T` has to run for
`int`, `string`, `float64` and any type the caller invents. The compiler could
compile one copy per type, like C++ templates, or compile one copy and pass
type information at run time, like Java. Go does something in between, called
GC shape stenciling with dictionaries. This chapter explains what that means,
shows it with a program that can be tested, and says what it implies for
speed.

Example code: [`examples/12-generics`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/12-generics)

## What the example shows

```text
$ go run ./examples/12-generics
compiled bodies of entry[T] and the type arguments that share each one:
  *Point, *int, *string
  MyInt, int
  []int
  []string
  chan int
  float64
  func()
  int64
  map[string]int
  string
one body, correct types: int main.MyInt *main.Point *string
one body, correct methods: 20 C 68 F
```

(Go 1.25.0, windows/amd64; the grouping is the same on Linux.) The function
`entry[T]` reports the address of the machine code that is running. `int` and
`MyInt` run the same code, and so do `*Point`, `*int` and `*string`. `int` and
`int64` do not, although both are 64 bits wide on this machine. Yet the shared
code still prints `main.MyInt` for a `MyInt` and calls the right `String`
method for `Celsius` and `Fahrenheit`. The rest of the chapter explains how.

## Stenciling by GC shape

Stenciling means making one copy of the generic code per instantiation. Go
does not make one per type. It makes one per **GC shape**. The
[implementation design document](https://go.googlesource.com/proposal/+/refs/heads/master/design/generics-implementation-gcshape.md)
defines it: two concrete types have the same GC shape if they have the same
underlying type, with one exception, that all pointer types have the same
shape. The name is about what the garbage collector and the code generator
need to know: size, alignment, and where the pointers are. Those are the same
for all types in a shape.

So the compiler groups type arguments like this:

- `int` and `type MyInt int` have the same underlying type: one shape.
- `*int`, `*string` and `*Point` are all pointers: one shape.
- `int` and `int64` have different underlying types: two shapes, even though
  the machine code might happen to be alike.
- `[]int` and `[]string` have different underlying types: two shapes. Maps,
  channels and funcs are not folded into the pointer shape either, as the
  example shows.

You can see the shapes in the compiler output. `go build -gcflags=-S` lists
symbols such as `main.entry[go.shape.int]` and `main.entry[go.shape.*uint8]`;
the second is the shape that all pointer types share. The runtime hides the
shape in tracebacks and in `runtime.FuncForPC` names, which print
`main.entry[...]`, so the example compares code addresses instead.

```mermaid
flowchart TD
    CALL["call sites:<br/>F[int], F[MyInt], F[*Point], F[*string], F[int64]"] --> SH{"GC shape of the type argument"}
    SH -- "int, MyInt" --> B1["F[go.shape.int]<br/>one compiled body"]
    SH -- "*Point, *string" --> B2["F[go.shape.*uint8]<br/>one compiled body"]
    SH -- "int64" --> B3["F[go.shape.int64]<br/>one compiled body"]
    B1 --- D1["dictionary for int"]
    B1 --- D2["dictionary for MyInt"]
    B2 --- D3["dictionary for *Point"]
    B2 --- D4["dictionary for *string"]
    B3 --- D5["dictionary for int64"]
```

## Dictionaries carry what the shape forgets

A body compiled for `go.shape.int` cannot know whether it was called with
`int` or `MyInt`. Anything that depends on the real type must come from
somewhere else. That is the **dictionary**: a read-only data block, created at
compile time for each distinct list of type arguments, and passed to the
shared body as a hidden first argument
([design document](https://go.googlesource.com/proposal/+/refs/heads/master/design/generics-implementation-dictionaries-go1.18.md)).
It holds:

- **Type descriptors** for the type arguments and for types derived from them,
  such as `[]T` or `map[K]V`. Converting a `T` to an `any`, calling
  `fmt.Sprintf("%T", v)` or doing a type switch on `any(v)` reads the
  descriptor from the dictionary. This is why `typeName(MyInt(1))` prints
  `main.MyInt` from a body compiled for `int`.
- **Method and interface data.** A call `v.String()` on a `T` constrained by
  `fmt.Stringer` cannot be resolved at compile time, because the shape does
  not say which `String`. The dictionary supplies the function to call. The
  example's `show(Celsius(20))` and `show(Fahrenheit(68))` run the same body
  with two dictionaries and reach two different methods.
- **Sub-dictionaries**, when a generic function calls another generic
  function with arguments derived from its own.

Dictionaries are produced during compilation, so there is no run-time cost to
build them, and the link step removes duplicates when several packages
instantiate the same function. The cost is at use: a lookup in the dictionary
where a stenciled copy would have had a constant.

## What this means for performance

The design trades compile time and binary size against run-time speed. Both
extremes were possible: full stenciling for every type (fast, large binaries,
slow builds) or a single body passing everything through interfaces (small,
slower). The shape approach keeps the number of copies bounded by the number
of distinct shapes, which is usually much smaller than the number of types.

Some consequences, with the caveat that the exact numbers depend on the
compiler version and the code:

- **Non-pointer shapes behave like hand-written code.** The body for
  `go.shape.int` has the size and layout of `int` built in, so arithmetic and
  comparison on a `T` constrained to numbers compile to plain instructions.
  Most generic code people write is this kind.
- **Pointer shapes pay for indirection.** Method calls through a constraint go
  through the dictionary and cannot be inlined into the shared body the way a
  direct call could. A generic function that calls methods in a hot loop can
  be slower than the same code taking an interface directly, or than a
  hand-written copy. Measure with a benchmark before changing a design for
  this.
- **Inlining and escape analysis work on the shape instantiation.** Small
  generic functions can still be inlined into callers, but what the compiler
  knows about `T` inside the shared body is limited to the shape and the
  constraint.
- **Binary size and build time grow with shapes, not with types.** Adding a
  tenth pointer type to a generic container adds a dictionary, not a body.

The language does not promise this strategy. The
[Go 1.18 release notes](https://go.dev/doc/go1.18#generics) and the
[language specification](https://go.dev/ref/spec#Instantiations) only
describe behaviour; stenciling by GC shape is how the gc compiler does it
today, and other compilers or later versions may choose differently.

## Where it happens in the compiler

The compiler's front end type-checks the generic function once, then writes
and reads it back in an intermediate form called unified IR, in
[`cmd/compile/internal/noder`](https://github.com/golang/go/tree/go1.25.0/src/cmd/compile/internal/noder).
When the reader finds an instantiation, it replaces each type argument by its
shape type and emits the dictionary alongside. The function body that comes
out is then optimised and compiled like any other function. The example tests
do not depend on this layout; they observe only the result, which is which
code runs.

## Simplifications in this chapter

- Only explicit instantiations such as `entry[int]()` are shown. Type
  inference does not change the result: once the type arguments are known the
  same shape and dictionary are chosen.
- Generic types with methods work the same way: the methods are compiled per
  shape and receive the dictionary. The chapter shows generic functions for
  brevity.
- Dictionary layout, derived types, sub-dictionaries and the encoding of
  method expressions on type parameters are left out, because the layout is an
  internal detail that changes between releases.
- The rule "shape is the underlying type, with pointers merged" is the one in
  the design document. The compiler has special cases that this chapter does
  not cover.
- Performance claims are qualitative. No benchmark is included because
  timings are not deterministic.

## Common misconceptions

- **"Go generics are implemented like C++ templates."** There is one compiled
  body per GC shape, not per type.
- **"Go generics box everything in interfaces."** Non-pointer shapes use the
  concrete layout directly. Only the type information that cannot be known
  from the shape comes from the dictionary.
- **"Two named types with the same underlying type always get separate
  code."** They share a body, as `int` and `MyInt` do, and still behave
  differently where it matters because of their dictionaries.
- **"`int` and `int64` share code because both are 64 bits."** Shapes follow
  the underlying type, not the size, so they are separate.
- **"A generic function is always as fast as the hand-written version."** It
  usually is for number-like types, but method calls on pointer-shaped type
  arguments go through the dictionary and can be slower.

## Check yourself

<details markdown="1">
<summary>1. You call <code>F[*Order]</code> and <code>F[*Customer]</code> for two struct types. How many compiled bodies of <code>F</code> are there, and how many dictionaries?</summary>

One body, for the pointer shape, and two dictionaries, one for each type
argument. The body treats the argument as a pointer and takes anything that
depends on the real type, such as its type descriptor or methods, from the
dictionary.
</details>

<details markdown="1">
<summary>2. <code>F[int]</code> and <code>F[time.Duration]</code>: same body or not?</summary>

Not the same. `time.Duration` is defined as `int64`, so its underlying type
is `int64`, not `int`. `Duration` shares a body with `int64`, and `int` has
its own.
</details>

<details markdown="1">
<summary>3. Inside a shared body, how does <code>fmt.Sprintf("%T", v)</code> print the right name?</summary>

Converting `v` to `any` needs a type descriptor. The body takes it from the
dictionary that the caller passed, which was built for the real type argument.
</details>

<details markdown="1">
<summary>4. Why can a generic function that calls a method in a hot loop be slower for pointer type arguments?</summary>

The shape does not say which method to call, so the call goes through the
dictionary instead of being a direct, inlinable call. For many programs this
is not measurable, so benchmark first.
</details>

## References

- Design documents: [GC shape stenciling](https://go.googlesource.com/proposal/+/refs/heads/master/design/generics-implementation-gcshape.md), [dictionaries (Go 1.18)](https://go.googlesource.com/proposal/+/refs/heads/master/design/generics-implementation-dictionaries-go1.18.md), [type parameters proposal](https://go.googlesource.com/proposal/+/refs/heads/master/design/43651-type-parameters.md)
- Go source at go1.25.0: [`cmd/compile/internal/noder`](https://github.com/golang/go/tree/go1.25.0/src/cmd/compile/internal/noder)
- [Go 1.18 release notes: generics](https://go.dev/doc/go1.18#generics), [language specification: instantiations](https://go.dev/ref/spec#Instantiations), [An introduction to generics](https://go.dev/blog/intro-generics)

Next: [How sync.Mutex works](13-mutex.md), the state word, spinning and starvation mode.
