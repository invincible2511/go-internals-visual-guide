---
title: Go slices explained
description: Go slices explained - the slice header, how append grows capacity, and the aliasing bugs that come from shared backing arrays.
---

# Go slices explained: header, append growth and aliasing

> [!TIP]
> **In one minute**
>
> - A slice is a small header of three parts: a pointer to an array, a length and a capacity. Passing a slice copies the header, not the elements.
> - Two slices can share one array. If there is spare capacity, `append` writes into that shared array, and the other slice sees the change.
> - When the array is full, `append` copies into a bigger one. Exact sizes vary, so if you know the final size, preallocate with `make([]T, 0, n)`.
> - So cap a sub-slice you hand out with a full slice expression like `base[:2:2]`, and have functions that append return the new slice.

A slice is a small value that describes part of an array. Most slice bugs
come from forgetting that two slices can describe the same array.

Example code: [`examples/03-slices`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/03-slices)

## The header

A slice value is three words: a pointer to the first element, a length and a
capacity. On 64-bit platforms that is 24 bytes. Passing a slice to a function
copies these three words, not the elements.

```mermaid
flowchart LR
    subgraph base["base := []int{1,2,3,4,5}"]
        b1["ptr"] --- b2["len 5"] --- b3["cap 5"]
    end
    subgraph head["head := base[:2]"]
        h1["ptr"] --- h2["len 2"] --- h3["cap 5"]
    end
    subgraph arr["backing array"]
        a0["1"] --- a1["2"] --- a2["3"] --- a3["4"] --- a4["5"]
    end
    b1 --> a0
    h1 --> a0
```

`head` has length 2 but capacity 5. Its capacity reaches to the end of
`base`'s array, and that is where the trouble starts.

## How `append` works

`append(s, v)`:

1. If `len(s) < cap(s)`, write `v` at `s[len(s)]` **in the existing array**
   and return a header with length + 1.
2. Otherwise allocate a bigger array, copy the elements, write `v`, and return
   a header pointing to the new array.

Case 1 is the aliasing trap:

```go
base := []int{1, 2, 3, 4, 5}
head := base[:2]
head = append(head, 99) // fits in cap, so it writes base[2]
fmt.Println(base)       // [1 2 99 4 5]
```

The fix is to limit the capacity with a full slice expression `base[:2:2]`,
or `slices.Clip(base[:2])`. Then `append` has no room and must copy.

```mermaid
flowchart TD
    A["append(s, v)"] --> B{"len(s) < cap(s)?"}
    B -- yes --> C["write into the SAME array; every slice sharing it sees the change"]
    B -- no --> D["allocate a larger array, copy, write; s is now independent"]
```

## Growth policy

When `append` needs a new array, `runtime.nextslicecap` in
[`runtime/slice.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/slice.go)
chooses the new capacity:

- If the required length is more than double the old capacity, use the
  required length.
- If the old capacity is below 256, double it.
- Otherwise grow by `(cap + 3*256) / 4` repeatedly, a smooth transition from
  2x towards 1.25x for large slices.

The result is then rounded up to the allocator's size class, so the final
capacity is often a little larger than the formula. The example prints:

```text
growth of []int (escapes to heap): 1 2 4 8 16 32 64 128 256 512 848 1280 1792 2560
growth of []int (does not escape): 4 8 16 32 64 128 256 512 848 1280 1792 2560
```

512 to 848 is not 1.25x or 2x: the formula gives 832, and 832 x 8 bytes
rounds up to the 6784-byte size class, which holds 848 ints.

The second line starts at 4. In Go 1.25 the compiler can give a slice that
does not escape a small stack buffer (32 bytes, so 4 ints) for its first
appends. `go build -gcflags=-m` reports `append does not escape` for that
line. This is a compiler optimization, not a language rule; the chapter
on [escape analysis](06-escape-analysis.md) shows more of it.

Do not depend on exact capacities. They change with element size, platform
and Go version. When you know the final size, preallocate with
`make([]T, 0, n)`: in the benchmark, 10,000 appends took 19 allocations
without preallocation and 1 with it.

## Other consequences of the header

- **A callee's `append` does not change the caller's length.** The callee has
  its own copy of the header. If the array had spare capacity the element is
  written, but the caller's length does not include it. Return the new slice
  instead.
- **A small sub-slice keeps the whole array alive.** `big[:16]` of a 1 MiB
  slice keeps 1 MiB reachable. Use `slices.Clone` to keep only what you need.
- **`for i, v := range s` copies each element into `v`.** Modifying `v` does
  not change the slice; use `s[i]`.

## Common misconceptions

- **"Slices are passed by reference."** Go passes everything by value. The
  header is copied; the array it points to is shared.
- **"`append` always returns a new slice."** It returns a new header. Whether
  it points to a new array depends on capacity.
- **"Capacity always doubles."** Only below 256 elements, and the size-class
  rounding adjusts it even there for some element sizes.
- **"A nil slice and an empty slice are different to use."** Both have length
  0 and work with `len`, `append` and `range`. They differ only when compared
  to `nil` and in some encoders (for example `encoding/json` writes `null` for
  a nil slice and `[]` for an empty one).

## Check yourself

<details markdown="1">
<summary>1. <code>a := make([]int, 3, 10); b := append(a, 1); c := append(a, 2)</code>. What is <code>b[3]</code>?</summary>

`2`. Both appends wrote into the same array at index 3 because `a` had spare
capacity. `c` overwrote what `b` wrote.
</details>

<details markdown="1">
<summary>2. How does <code>s[low:high:max]</code> prevent aliasing bugs?</summary>

It sets the capacity to `max - low`. With `max == high` there is no spare
capacity, so the next `append` must allocate a new array.
</details>

<details markdown="1">
<summary>3. Why does a function that appends to a slice parameter usually need to return the slice?</summary>

The function has its own copy of the header. Changes to its length (and to the
pointer, if it reallocated) are not visible to the caller.
</details>

<details markdown="1">
<summary>4. Why is the growth from 512 to 848 elements for <code>[]int</code>?</summary>

The formula gives 512 + (512 + 768) / 4 = 832, then the allocation is rounded
up to the next size class (6784 bytes), which fits 848 eight-byte ints.
</details>

## References

- [The Go Programming Language Specification: Slice types, Slice expressions, Appending and copying slices](https://go.dev/ref/spec#Slice_types)
- [Go Slices: usage and internals](https://go.dev/blog/slices-intro) (Go blog)
- [Arrays, slices (and strings): The mechanics of 'append'](https://go.dev/blog/slices) (Go blog)
- Go source: [`runtime/slice.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/slice.go) (`growslice`, `nextslicecap`)
- [Go 1.25 release notes: compiler](https://go.dev/doc/go1.25#compiler)
- [`slices` package](https://pkg.go.dev/slices) (`Clip`, `Clone`)
