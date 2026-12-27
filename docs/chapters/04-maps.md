---
title: How Go maps work (Swiss tables)
description: How Go maps work since Go 1.24 - Swiss table groups, control words, H1/H2 hashes, table splitting, and why iteration order is random.
---

# How Go maps work: Swiss tables since Go 1.24

> [!TIP]
> **In one minute**
>
> - Since Go 1.24, maps use Swiss tables: slots in groups of 8, plus one control byte per slot that holds 7 bits of the key's hash.
> - A lookup checks 8 control bytes in one step and compares full keys only for matches. Tables split at 1024 slots, so no insert does huge work.
> - Iteration order is random on purpose. When order matters, sort the keys, for example with `slices.Sorted(maps.Keys(m))`.
> - So guard a map that several goroutines write with a mutex: concurrent writes can stop the program with a fatal error that `recover` cannot catch.

Go 1.24 replaced the map implementation. The old design used buckets of 8
entries chained with overflow buckets. The current one, in
[`internal/runtime/maps`](https://github.com/golang/go/tree/go1.25.0/src/internal/runtime/maps),
is based on Abseil's **Swiss table** design with changes for Go's needs. The
language-level behaviour did not change. This chapter describes the new design
at a conceptual level.

Example code: [`examples/04-maps`](https://github.com/invincible2511/go-internals-visual-guide/tree/main/examples/04-maps)

## The vocabulary

Taken from the design comment at the top of
[`map.go`](https://github.com/golang/go/blob/go1.25.0/src/internal/runtime/maps/map.go):

- **Slot**: storage for one key and its value.
- **Group**: 8 slots plus an 8-byte **control word**, one control byte per slot.
- **Control byte**: says whether the slot is empty, deleted (a tombstone) or
  in use. If in use, it also stores the low 7 bits of the key's hash, called
  **H2**.
- **H1**: the remaining upper 57 bits of the hash (on 64-bit platforms). H1 selects
  where probing starts.
- **Table**: an open-addressing hash table made of groups.
- **Directory**: an array of tables. The top bits of the hash choose the table.

```mermaid
flowchart TB
    K["key"] --> H["hash(key, per-map seed)"]
    H --> TOP["top bits: pick a table in the directory"]
    H --> H1["H1 (upper 57 bits): pick the first group to probe"]
    H --> H2["H2 (low 7 bits): stored in the control byte"]
    subgraph DIR["directory"]
        T0["table 0"]
        T1["table 1"]
    end
    TOP --> DIR
    subgraph G["one group"]
        CW["control word: 8 bytes, one per slot"]
        S["8 slots: key/value pairs"]
    end
    T1 --> G
```

## A lookup

1. Hash the key with the map's random seed.
2. Use the top bits to pick a table (when there is more than one).
3. Use H1 to pick the first group in that table.
4. Compare H2 against all 8 control bytes **at once** with bit tricks on the
   64-bit word (SIMD instructions on amd64). This yields the slots whose 7-bit hash
   matches.
5. For each candidate, compare the full key. A 7-bit match is a false positive
   about 1 time in 128, so the full comparison is always needed.
6. If the group has no match but has an empty slot, the key is not present.
   Otherwise move to the next group in the probe sequence (quadratic probing)
   and repeat.

```mermaid
flowchart TD
    A["group chosen from H1"] --> B["match H2 against 8 control bytes in parallel"]
    B --> C{"any candidate slot?"}
    C -- yes --> D{"full key equal?"}
    D -- yes --> FOUND["found"]
    D -- no --> C2{"more candidates?"}
    C2 -- yes --> D
    C2 -- no --> E
    C -- no --> E{"group has an EMPTY slot?"}
    E -- yes --> MISSING["not in map"]
    E -- no --> NEXT["next group in probe sequence"] --> B
```

The point of the control word is that most of the work happens on 8 bytes that
sit together in memory, instead of following overflow pointers.

## Deletes and growth

- **Deletes** cannot simply mark a slot empty when the group is full, because
  an empty slot ends probing and would hide keys that probed past this group.
  Such slots become tombstones. Tombstones are cleared when a table grows.
- **Growth** happens per table. A table holds at most 1024 slots
  (`maxTableCapacity`). Below that, a full table is replaced by one twice the
  size. At the limit, it **splits** into two tables, and the directory may
  double. This is extendible hashing. It bounds how much work a single insert
  can trigger, which replaces the old design's incremental bucket evacuation.
- **Small maps**: a map that has never held more than 8 entries is just one
  group, with no directory and no table.

The benchmark in the example shows what a size hint saves. Inserting 10,000
ints took 79 allocations without a hint and 33 with `make(map[int]int, 10000)`,
and about a third of the time.

## Iteration order is random on purpose

The spec says map iteration order is unspecified. The implementation makes it
random: each `range` picks a random starting table and a random slot offset.
Running the example prints:

```text
iteration 1: f a b c d e
iteration 2: d e f a b c
iteration 3: a b c d e f
```

For this 6-entry map (a single group) the orders are rotations of each other,
because only the starting slot changes. That is an implementation detail and
not something to rely on either. For a stable order, sort the keys:
`slices.Sorted(maps.Keys(m))`.

The spec also allows the map to change during `range`: a deleted entry not yet
reached will not be produced, and an added entry may or may not be.

## Concurrency

Maps are not safe for concurrent use when at least one goroutine writes. The
runtime detects some concurrent writes and stops the program with
`fatal error: concurrent map writes`. This is a fatal error, not a panic, so
`recover` cannot catch it. Use a `sync.Mutex`/`sync.RWMutex` around the map,
or `sync.Map` for its specific use cases.

## Simplifications in this chapter

- The exact control-byte encoding, the probe sequence formula and the load
  factor (7/8 per group on average) are not covered.
- Iteration during growth is complex: the iterator keeps walking the old table
  and looks entries up in the new one to return current values. See the
  "Iteration" section in `map.go`.
- On 32-bit platforms the H1/H2 split works on a 32-bit hash.

## Common misconceptions

- **"Go maps still use buckets with overflow chains."** That was the
  implementation up to Go 1.23. Since Go 1.24 it is Swiss tables (the old
  design was kept behind `GOEXPERIMENT=noswissmap` during the transition).
- **"Iteration order is insertion order"** or **"sorted"**. Neither.
- **"Maps are passed by reference."** A map value is a pointer to the runtime
  structure, so the callee sees the same entries. Assigning a new map to the
  parameter does not affect the caller.
- **"`delete` returns memory to the OS."** Deleting entries does not shrink a
  map's tables. To release memory, copy the live entries into a new map.

## Check yourself

<details markdown="1">
<summary>1. What does the control word let a lookup do that a classic linear probe cannot?</summary>

Check 8 slots in one operation. Comparing the 7-bit H2 against all 8 control
bytes at once narrows the search to a few candidate slots before any key is
compared.
</details>

<details markdown="1">
<summary>2. Why is a deleted slot in a full group marked as a tombstone instead of empty?</summary>

Lookups stop at the first group with an empty slot. Marking it empty could end
a probe sequence early and hide a key stored in a later group.
</details>

<details markdown="1">
<summary>3. Why does the map split tables instead of growing one giant table?</summary>

Growing a table means rehashing every entry in it. Capping table size at 1024
slots and splitting bounds the cost of any single grow.
</details>

<details markdown="1">
<summary>4. Can you <code>recover</code> from "concurrent map writes"?</summary>

No. It is a fatal runtime error that ends the program.
</details>

## References

- Go source: [`internal/runtime/maps/map.go`](https://github.com/golang/go/blob/go1.25.0/src/internal/runtime/maps/map.go) (design comment) and [`table.go`](https://github.com/golang/go/blob/go1.25.0/src/internal/runtime/maps/table.go)
- [Faster Go maps with Swiss Tables](https://go.dev/blog/swisstable) (Go blog, 2025)
- [Go 1.24 release notes: runtime](https://go.dev/doc/go1.24#runtime)
- [Abseil: Swiss Tables design notes](https://abseil.io/about/design/swisstables)
- [The Go Programming Language Specification: Map types, For statements with range clause](https://go.dev/ref/spec#Map_types)
