---
title: Go interfaces explained
description: Go interfaces explained - iface and eface layout, itab method tables, dynamic type and value, and why a nil pointer in an interface is not nil.
---

# Go interfaces explained: itab, dynamic types and the nil interface trap

> [!TIP]
> **In one minute**
>
> - An interface value is two words: one that describes the stored type, and one that points to the data. Most interface surprises follow from this.
> - An interface is nil only when both words are nil. A nil pointer stored in an `error` still has a type, so `err != nil` is true.
> - A method call through an interface goes through a method table (the itab). It is cheap, but it can block inlining, and storing a value can allocate.
> - So return a literal `nil` when there is no error, and declare error variables as `error`, not as a concrete pointer type.

An interface value is two words: something that describes the dynamic type,
and a pointer to the data. Most interface surprises, including the famous
"non-nil nil error", follow directly from that.

Example code: [`examples/05-interfaces`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/05-interfaces)

## Two layouts

From [`runtime/runtime2.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/runtime2.go):

```go
type eface struct { // empty interface: any
    _type *_type
    data  unsafe.Pointer
}

type iface struct { // interface with methods
    tab  *itab
    data unsafe.Pointer
}
```

An `itab` (defined in `internal/abi` as `ITab`) pairs one interface type with
one concrete type and holds the method table:

```go
type ITab struct {
    Inter *InterfaceType
    Type  *Type
    Hash  uint32     // copy of Type.Hash, used by type switches
    Fun   [1]uintptr // variable sized: one code pointer per interface method
}
```

```mermaid
flowchart LR
    subgraph IV["var r io.Reader = f (f is *os.File)"]
        TAB["tab"]
        DATA["data"]
    end
    subgraph ITAB["itab for (io.Reader, *os.File)"]
        I["Inter: io.Reader"]
        T["Type: *os.File"]
        F["Fun[0]: (*os.File).Read"]
    end
    TAB --> ITAB
    DATA --> OBJ["os.File value"]
```

A method call `r.Read(p)` loads `tab.Fun[0]` and calls it with `data` as the
receiver. That indirect call is the cost of an interface call; it also
usually prevents inlining unless the compiler can devirtualize the call.

**Where itabs come from.** For conversions the compiler can see, it emits the
itab statically. For dynamic cases (a type assertion from `any` to an
interface, for example) the runtime builds the itab on first use and caches it
in a global hash table (`itabTable` in
[`runtime/iface.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/iface.go)).

**What `data` points to.** Interfaces hold a pointer. Storing a pointer-shaped
value (a pointer, map, channel or func) stores it directly. Storing anything
else usually means the value is copied to the heap and `data` points at the
copy. The runtime avoids that allocation for some values, such as zero-size
values and small integers, which it serves from a static table.

## The nil interface trap

An interface is `nil` only when **both** words are nil. A nil `*T` stored in
an interface has a type word, so the interface is not nil.

```go
func find(key string) error {
    var err *NotFoundError // nil pointer
    if key == "missing" {
        err = &NotFoundError{Key: key}
    }
    return err // returns (type=*NotFoundError, data=nil): != nil
}
```

```mermaid
flowchart LR
    subgraph A["var e error = nil"]
        A1["type: nil"] --- A2["data: nil"]
    end
    subgraph B["var p *NotFoundError; var e error = p"]
        B1["type: *NotFoundError"] --- B2["data: nil"]
    end
    A --> R1["e == nil is true"]
    B --> R2["e == nil is false"]
```

The example reads the two words with `unsafe` to make this visible (do not do
this in real code):

```text
findBuggy: err == nil? false, dynamic type *main.NotFoundError, value <nil>
findFixed: err == nil? true
any(nil *T): type word set=true, data word set=false
any(nil):    type word set=false, data word set=false
```

The fix is to return a literal `nil` on success, and to declare error
variables with the interface type (`var err error`), not a concrete pointer
type.

## Comparison and assertions

- Two interface values are equal if their dynamic types are identical and
  their values are equal. `any(int32(1)) == any(int64(1))` is false.
- Comparing interfaces whose dynamic type is not comparable (a slice, map or
  func) compiles but **panics** at run time. This matters for map keys of type
  `any`.
- `v := x.(T)` panics if `x` does not hold a `T`; `v, ok := x.(T)` does not.
  When `T` is an interface type, the assertion checks the method set, which
  needs an itab lookup.

## Method sets decide what satisfies an interface

Methods with a value receiver belong to both `T` and `*T`. Methods with a
pointer receiver belong only to `*T`. So if `Inc` has a pointer receiver, a
`counter` value does not satisfy `interface{ Inc() }`, but `&counter{}` does.
The test `TestMethodSets` shows both cases.

## Common misconceptions

- **"An interface holding a nil pointer is nil."** It is not; the type word is
  set.
- **"Converting to an interface is free."** It can allocate when the value is
  not pointer-shaped and escapes. Escape analysis and the runtime remove some
  of these allocations.
- **"Interfaces are slow."** An interface call is an indirect call, a few
  nanoseconds at most. The bigger cost is often lost inlining and the heap
  allocation of the boxed value, which matters only in hot paths.
- **"`any` means dynamic typing."** The dynamic type is fixed when the value is
  stored. Getting it back requires an assertion or a type switch.

## Check yourself

<details markdown="1">
<summary>1. What is the difference between <code>iface</code> and <code>eface</code>?</summary>

`eface` (for `any`) stores the dynamic type directly. `iface` (for interfaces
with methods) stores an `itab`, which holds the dynamic type plus the method
table for that interface.
</details>

<details markdown="1">
<summary>2. A function returns <code>(*MyErr)(nil)</code> as an <code>error</code>. Why is <code>err != nil</code> true?</summary>

The interface's type word is `*MyErr`. Only an interface whose type and data
words are both nil compares equal to `nil`.
</details>

<details markdown="1">
<summary>3. When can <code>a == b</code> on two <code>any</code> values panic?</summary>

When both hold the same uncomparable dynamic type, such as `[]int`. If the
dynamic types differ, the result is simply false.
</details>

<details markdown="1">
<summary>4. Why does <code>var _ incrementer = counter{}</code> fail to compile when <code>Inc</code> has a pointer receiver?</summary>

The method set of the value type `counter` does not include methods with a
pointer receiver. Only `*counter` has `Inc`.
</details>

## References

- [The Go Programming Language Specification: Interface types, Method sets, Comparison operators, Type assertions](https://go.dev/ref/spec#Interface_types)
- [Go FAQ: Why is my nil error value not equal to nil?](https://go.dev/doc/faq#nil_error)
- Go source: [`runtime/iface.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/iface.go), [`runtime/runtime2.go`](https://github.com/golang/go/blob/go1.25.0/src/runtime/runtime2.go), [`internal/abi/iface.go`](https://github.com/golang/go/blob/go1.25.0/src/internal/abi/iface.go)
- Russ Cox, [Go Data Structures: Interfaces](https://research.swtch.com/interfaces) (2009; the layout has evolved but the idea is the same)
- [The Laws of Reflection](https://go.dev/blog/laws-of-reflection) (Go blog)
