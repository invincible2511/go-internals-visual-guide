---
title: How unsafe and zero-copy conversions work
description: What unsafe.Pointer allows, the valid conversion patterns, why uintptr is not a pointer to the garbage collector, struct layout and padding, and zero-copy string and byte slice conversion.
---

# How unsafe and zero-copy conversions work

> [!TIP]
> **In one minute**
>
> - The `unsafe` package lets code step around the type system. The garbage collector and the memory model still apply, and only six documented patterns are valid.
> - A `uintptr` is just a number that the garbage collector ignores. Never keep a pointer in one and convert it back on a later line.
> - Field order changes struct size, because the compiler adds padding to keep fields aligned. Largest fields first can shrink a struct, for example from 24 to 16 bytes.
> - `unsafe.String` and `unsafe.Slice` convert without copying, but then the bytes must never change. So use them only when a profile shows the copy matters.

The `unsafe` package lets a program step around the type system. It does not
turn off the garbage collector or the memory model, so every use comes with
rules that the compiler cannot check for you. This chapter covers the valid
`unsafe.Pointer` patterns, the `uintptr` trap, struct size and padding, and
the string and slice helpers that make zero-copy conversion possible.

Example code: [`examples/18-unsafe-zero-copy`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/18-unsafe-zero-copy)

## What the example shows

```text
$ go run ./examples/18-unsafe-zero-copy
Padded size: 24
Packed size: 16
string shares bytes: true
```

(Go 1.25.0, 64-bit platform.) Two structs hold the same fields in a different
order and differ by 8 bytes. A string built from a byte slice points at the
same memory as the slice, which the test shows by comparing data pointers and
then changing the slice and watching the string change.

## The pointer types

```mermaid
flowchart TD
    A["*T"] <-->|"allowed"| B["unsafe.Pointer"]
    B <-->|"allowed"| C["*U"]
    B <-->|"allowed, but the result is only a number"| D["uintptr"]
    D -.->|"GC does not see it as a reference"| E["object may be freed or moved"]
```

`unsafe.Pointer` can be converted to and from any pointer type and to and from
`uintptr`. A `uintptr` is an ordinary integer. The garbage collector does not
treat it as a reference, so an object kept alive only by a `uintptr` can be
freed. Stacks can also grow and move, which changes the address of a local
variable. Go's heap objects do not move today, but the rules do not promise
that.

## The six valid patterns

The [`unsafe.Pointer` documentation](https://pkg.go.dev/unsafe@go1.25.0#Pointer)
lists exactly six patterns. Anything else is invalid, even if it works today.

1. **Convert `*T1` to `*T2`.** Valid if `T2` is no larger than `T1` and both
   share an equivalent memory layout. Example: reading a `float64`'s bits as a
   `uint64`.
2. **Convert `Pointer` to `uintptr`, without converting back.** Useful for
   printing an address. The integer is not a reference.
3. **Convert to `uintptr`, do arithmetic, convert back, in one expression.**
   Example: `unsafe.Pointer(uintptr(p) + offset)`. The result must still point
   into the original object. In current Go, prefer `unsafe.Add(p, offset)`.
4. **Convert a `Pointer` to `uintptr` when calling a function such as
   `syscall.Syscall`.** The compiler keeps the object alive for the duration
   of the call, but only when the conversion appears in the argument list.
5. **Convert the result of `reflect.Value.Pointer` or `UnsafeAddr` from
   `uintptr` to `Pointer`.** It must be in the same expression as the call.
6. **Convert a `reflect.SliceHeader` or `StringHeader` data field to or from
   `Pointer`.** These types are deprecated. Use `unsafe.String`,
   `unsafe.StringData`, `unsafe.Slice` and `unsafe.SliceData` instead.

The common thread in 3 to 5 is that the `uintptr` never lives in a variable.
If you write `u := uintptr(p)` and convert `u` back on a later line, the
object may have been collected in between, and `go vet` reports
"possible misuse of unsafe.Pointer".

## Size, alignment and offset

`unsafe.Sizeof`, `Alignof` and `Offsetof` return constants evaluated at
compile time, in bytes. Each field must start at a multiple of its alignment,
and the struct size is rounded up to a multiple of the largest field
alignment. The compiler inserts padding to get there and never reorders
fields.

```mermaid
flowchart TD
    subgraph P["Padded: 24 bytes"]
        direction TB
        P1["A bool at 0"] --> P2["padding 1 to 7"]
        P2 --> P3["B int64 at 8"]
        P3 --> P4["C bool at 16"]
        P4 --> P5["padding 17 to 23"]
    end
    subgraph Q["Packed: 16 bytes"]
        direction TB
        Q1["B int64 at 0"] --> Q2["A bool at 8"]
        Q2 --> Q3["C bool at 9"]
        Q3 --> Q4["padding 10 to 15"]
    end
```

The numbers above hold on amd64 and arm64, where `int64` aligns to 8. On
32-bit platforms `int64` may align to 4, so the sizes differ. The test skips
itself unless pointers are 8 bytes. Putting the largest fields first is a
cheap way to shrink structs that you allocate in large numbers.

## Zero-copy string and slice conversion

A string is a pointer and a length. A slice is a pointer, a length and a
capacity. Since Go 1.20 four functions expose these parts without the old
header types:

- `unsafe.StringData(s)` returns `*byte` for the string's bytes.
- `unsafe.String(ptr, n)` builds a string from a `*byte` and a length.
- `unsafe.SliceData(b)` returns `*T` for the slice's backing array.
- `unsafe.Slice(ptr, n)` builds a slice from a pointer and a length.

Combining them converts without copying:

```go
func BytesToString(b []byte) string {
    return unsafe.String(unsafe.SliceData(b), len(b))
}

func StringToBytes(s string) []byte {
    return unsafe.Slice(unsafe.StringData(s), len(s))
}
```

The price is that Go's guarantee that strings are immutable now depends on you.
If you change `b` after `BytesToString(b)`, the string changes, and a string
used as a map key or already hashed becomes corrupt. Writing to the result of
`StringToBytes` is worse: string literals live in read-only memory, so the
write faults. Use these only when a profile shows the copy matters and the
data has a clear owner. Also note `unsafe.StringData` of an empty string may
be any pointer, and `unsafe.Slice` of a nil pointer is only valid with length
0.

## When the compiler already avoids the copy

Several safe-looking conversions allocate nothing, so you do not need `unsafe`
for them:

- `m[string(b)]` for a map lookup does not copy `b`.
- `string(b) == "x"` and other comparisons, and `switch string(b)`.
- `for i, c := range []byte(s)` ranging over a conversion.
- `"a" + string(b)` concatenation, when the result does not escape and the
  temporary buffer is small.
- `[]byte(s)` that is never written to and does not escape may alias the
  string since Go 1.22, but the language still guarantees the copy semantics.
- Conversions of small results that do not escape use a stack buffer of 32
  bytes.

These are optimizations in the compiler, not language guarantees, but they are
stable and the test checks the map lookup case with `testing.AllocsPerRun`.
Assigning `m[string(b)] = v` is different: the key must outlive `b`, so it
copies.

## Common mistakes

- **Keeping a `uintptr` in a variable and converting back later.**
- **Pointer arithmetic that leaves the original allocation.** One past the end
  is invalid too, because it may point into the next object.
- **Casting to a larger type.** `*[8]byte` to `*uint64` is fine; the reverse
  from a 4 byte object reads past it.
- **Mutating after a zero-copy conversion.**
- **Assuming struct layout is portable.** Sizes and offsets depend on the
  platform, and Go gives no promise about layout across versions beyond the
  spec's alignment rules.
- **Using `unsafe` to hide pointers in integer types.** That hides them from
  the garbage collector.

## Simplifications in this chapter

- The compiler's checkptr instrumentation (`-race` and `-d=checkptr`), which
  catches many invalid conversions at run time, is not covered.
- Struct layout for arrays of structs, zero-size trailing fields and the exact
  alignment rules per architecture are not listed in full.
- Stack growth and how pointers are adjusted when a stack moves is not walked
  through.
- The compiler's escape analysis for the `string(b)` cases is described, not
  traced.

## Common misconceptions

- **"`uintptr` keeps an object alive."** It is an integer. Only a real
  pointer does.
- **"unsafe makes code faster."** Only when it removes a copy or allocation
  that matters. Measure first.
- **"A converted string is a snapshot."** With `unsafe.String` it is a view.
- **"Reordering fields never matters."** It changes the size, which changes
  cache use and memory for large slices of structs.

## Check yourself

<details markdown="1">
<summary>1. Why is <code>u := uintptr(p); q := unsafe.Pointer(u)</code> invalid?</summary>

Between the two lines `u` is only an integer. The object `p` pointed at may
be collected or its stack may move, so `q` can dangle. The conversion and
arithmetic must happen in one expression.
</details>

<details markdown="1">
<summary>2. What is the size of <code>struct{a bool; b int64; c bool}</code> on amd64?</summary>

24 bytes: one byte, 7 padding, 8 for the `int64`, one byte, 7 padding.
Ordering the `int64` first gives 16.
</details>

<details markdown="1">
<summary>3. How do you prove two values share memory in a test?</summary>

Compare `unsafe.StringData(s)` with `unsafe.SliceData(b)`, and optionally
mutate one and observe the other.
</details>

<details markdown="1">
<summary>4. Why does <code>m[string(b)]</code> not allocate?</summary>

The compiler knows the temporary string is only used for the lookup and
passes the bytes directly, so no copy is needed.
</details>

Next: [How reflection works](19-reflection.md), which builds on the same type descriptors.

## References

- [`unsafe` package documentation](https://pkg.go.dev/unsafe@go1.25.0)
- [The Go specification: package unsafe](https://go.dev/ref/spec#Package_unsafe)
- [The Go specification: size and alignment guarantees](https://go.dev/ref/spec#Size_and_alignment_guarantees)
- Go source at go1.25.0: [`cmd/compile/internal/walk/convert.go`](https://github.com/golang/go/blob/go1.25.0/src/cmd/compile/internal/walk/convert.go), [`runtime/string.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/string.go), [`runtime/unsafe.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/unsafe.go)
