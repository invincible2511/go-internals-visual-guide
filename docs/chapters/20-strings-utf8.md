---
title: How strings and UTF-8 work
description: The string header, immutability and substring sharing, indexing bytes versus ranging over runes, UTF-8 decoding and U+FFFD, concatenation cost, strings.Builder and its copy check, and conversions to []byte and []rune.
---

# How strings and UTF-8 work

> [!TIP]
> **In one minute**
>
> - A Go string is two words: a pointer to read-only bytes and a length. Copying or slicing a string never copies the bytes.
> - `len(s)` and `s[i]` work in bytes. `for range` decodes UTF-8 into runes (code points), and invalid bytes come out as U+FFFD instead of failing.
> - `s += x` in a loop copies the growing result every time. A `strings.Builder` appends instead, and `String()` hands back its bytes without copying.
> - So use `strings.Clone` to keep a small piece of a huge string without the rest, and never copy a `strings.Builder` after writing to it.

A Go string is a read-only sequence of bytes. It is conventionally UTF-8 text,
but the language does not enforce that. This chapter covers the string header,
why substrings are cheap, the difference between bytes and runes, what happens
to invalid input, what concatenation costs, how `strings.Builder` avoids that
cost, and when conversions copy.

Example code: [`examples/20-strings-utf8`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/20-strings-utf8)

## What the example shows

```text
$ go run ./examples/20-strings-utf8
6 3
[104 195 169 228 184 150]
[104 233 19990]
[97 65533 98]
é true
go-str
```

(Go 1.25.0.) The string `"hé世"` has 6 bytes but 3 runes. Indexing gives bytes,
ranging gives runes, a stray `0xff` byte becomes U+FFFD, a substring shares the
original data, and a pre-sized Builder joins parts.

## The string header

```mermaid
flowchart TD
    A["string value: 2 words"] --> B["pointer to first byte"]
    A --> C["length in bytes"]
    B --> D["read-only bytes: h, 0xC3 0xA9, 0xE4 0xB8 0x96"]
    E["s[1:3]: another header"] --> F["pointer = base + 1, length 2"]
    F --> D
```

A string value is two words: a pointer to the first byte and a length in
bytes. There is no capacity and no terminator. `len(s)` reads the second word
and counts bytes, not characters. Because the bytes are never modified, a
string can be copied freely: copying the header does not copy the data.

## Immutability and substrings

`s[i:j]` builds a new header with the pointer moved forward and a new length.
No bytes are copied, and the cost does not depend on the length. The example
checks this by comparing `unsafe.StringData` of a string and its substring.

The flip side is retention. A tiny substring of a huge string keeps the whole
backing array reachable. To release it, copy the part you need, for example
with `strings.Clone`.

## Indexing bytes, ranging runes

`s[i]` is the byte at offset `i`, of type `byte`. It is not a character, and
for a multi-byte character it gives one piece of its encoding.

`for i, r := range s` decodes UTF-8. On each step `i` is the byte offset where
the rune starts and `r` is the code point, so `i` jumps by 1 to 4 bytes. A
`rune` is an alias for `int32`. A "character" the user sees may be several
runes (a letter plus a combining mark), which neither loop handles.

UTF-8 encodes code points in 1 to 4 bytes. ASCII is one byte. Continuation
bytes always look like `10xxxxxx`, so a decoder can find the start of the next
rune from any position, and any byte below 0x80 is always a whole character.

## Invalid sequences

Decoding never fails. When the bytes at a position are not valid UTF-8,
`range` and `utf8.DecodeRuneInString` yield `utf8.RuneError` (U+FFFD) with width
1, then continue at the next byte. So `"a\xffb"` ranges as `a`, U+FFFD, `b`.

Width matters: `utf8.DecodeRuneInString("")` also returns `RuneError`, but
with width 0, and a genuine encoded U+FFFD has width 3. Use the width, or
`utf8.ValidString`, to tell these apart. Overlong forms, surrogate halves and
values above U+10FFFF are all invalid.

## Concatenation cost

`a + b` allocates a new string of length `len(a)+len(b)` and copies both. In a
loop, `s += x` copies the growing result every time, so building from many
pieces costs quadratic time in total bytes. A single expression like
`a + b + c` is done in one allocation. The compiler may use a small stack
buffer when the result does not escape and is short.

## strings.Builder

```mermaid
flowchart TD
    A["WriteString(p)"] --> B{"copy check"}
    B -->|"first use: store own address"| C["append p to buf"]
    B -->|"stored address == own address"| C
    B -->|"different address"| D["panic: illegal use of non-zero Builder copied by value"]
    C --> E["String(): unsafe.String over buf, no copy"]
```

A `Builder` holds a `[]byte` that grows by append, so the total work is
amortized linear. `Grow(n)` reserves room up front, which the example uses to
get a single allocation. `String()` returns the buffer as a string without
copying, using `unsafe.String`. That is only safe because the Builder never
writes to bytes it has already exposed, it only appends.

The copy check protects that. The Builder stores a pointer to itself on first
write. If a copy is written to later, its address differs from the stored one
and it panics. Copying a Builder would let two values append to the same
backing array and overwrite bytes of a string already handed out. Copying a
zero Builder is allowed, which is why the test copies one that has data.

## Conversions

- `[]byte(s)` allocates and copies, since the slice is mutable and the string
  is not. `string(b)` does the same in reverse.
- `[]rune(s)` decodes the whole string into a new `[]rune`, replacing invalid
  bytes with U+FFFD. `string(runes)` encodes back, so a round trip can change
  the bytes.
- The compiler skips the copy in some cases it can prove safe, such as
  `for range []byte(s)`, map lookups `m[string(b)]`, comparisons, and short
  concatenations. Do not rely on this beyond what you measure.
- `string(r)` for an integer `r` makes a one-rune string. `go vet` flags
  `string(int)` conversions that are probably mistakes.

## Simplifications in this chapter

- Grapheme clusters, normalization and `golang.org/x/text` are not covered.
- The exact growth policy of `append` inside Builder is not given.
- The compiler's concatenation helpers and temporary buffer sizes are
  described, not traced.
- Escape analysis decisions for the conversion optimizations are not shown.

## Common misconceptions

- **"`len(s)` is the number of characters."** It is the number of bytes.
- **"`s[i]` is a rune."** It is a byte.
- **"Slicing a string copies it."** It copies a two word header.
- **"Invalid UTF-8 makes a string invalid."** Strings can hold any bytes. Only
  decoding substitutes U+FFFD.
- **"A Builder is safe to copy."** After first use it panics on write.

## Check yourself

<details markdown="1">
<summary>1. What are the two words of a string header?</summary>

A pointer to the first byte and a length in bytes.
</details>

<details markdown="1">
<summary>2. Why can <code>s[1:3]</code> be O(1)?</summary>

It only builds a new header pointing into the same read-only bytes.
</details>

<details markdown="1">
<summary>3. How do you tell an invalid byte from a real U+FFFD when decoding?</summary>

The invalid byte decodes with width 1, a real U+FFFD has width 3.
</details>

<details markdown="1">
<summary>4. Why does <code>strings.Builder</code> panic when a used copy is written?</summary>

Two Builders would share one buffer and could overwrite bytes of a string
already returned by `String()`. It detects the copy by comparing a stored self
pointer with its own address.
</details>

## References

- [The Go Programming Language Specification: String types, For statements with range clause, Conversions](https://go.dev/ref/spec)
- [Strings, bytes, runes and characters in Go](https://go.dev/blog/strings)
- [`unicode/utf8` package documentation](https://pkg.go.dev/unicode/utf8@go1.25.0)
- [`strings` package documentation](https://pkg.go.dev/strings@go1.25.0)
- Go source at go1.25.0: [`strings/builder.go`](https://github.com/golang/go/blob/go1.25.0/src/strings/builder.go), [`unicode/utf8/utf8.go`](https://github.com/golang/go/blob/go1.25.0/src/unicode/utf8/utf8.go), [`runtime/string.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/string.go)
