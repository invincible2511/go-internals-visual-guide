package main

import (
	"slices"
	"testing"
)

// Appending to a sub-slice that has spare capacity writes into the parent.
func TestAppendToSubsliceOverwritesParent(t *testing.T) {
	base := []int{1, 2, 3, 4, 5}
	head := base[:2]
	head = append(head, 99)

	if base[2] != 99 {
		t.Fatalf("base[2] = %d, want 99 (shared backing array)", base[2])
	}
	if &head[0] != &base[0] {
		t.Fatal("head and base should share a backing array")
	}
}

// A full slice expression caps the sub-slice, so append has to copy.
func TestFullSliceExpressionPreventsOverwrite(t *testing.T) {
	base := []int{1, 2, 3, 4, 5}
	head := base[:2:2]
	head = append(head, 99)

	if !slices.Equal(base, []int{1, 2, 3, 4, 5}) {
		t.Fatalf("base = %v, want it unchanged", base)
	}
	if &head[0] == &base[0] {
		t.Fatal("append beyond cap should have moved head to a new array")
	}
}

// slices.Clip does the same thing as s[:len(s):len(s)].
func TestClipPreventsOverwrite(t *testing.T) {
	base := []int{1, 2, 3, 4, 5}
	head := slices.Clip(base[:2])
	_ = append(head, 99)
	if base[2] != 3 {
		t.Fatalf("base[2] = %d, want 3", base[2])
	}
}

// Once append reallocates, the two slices are independent.
func TestAppendBeyondCapDetaches(t *testing.T) {
	a := make([]int, 3, 3)
	b := append(a, 4) // must reallocate
	b[0] = 100
	if a[0] != 0 {
		t.Fatalf("a[0] = %d, want 0: b should have its own array", a[0])
	}
}

// The callee gets a copy of the header. Its append changes its own length,
// not the caller's, even when the write lands in the shared array.
func TestCallerDoesNotSeeCalleeAppend(t *testing.T) {
	s := make([]int, 1, 10)
	addOne := func(s []int) { s = append(s, 42); _ = s }
	addOne(s)

	if len(s) != 1 {
		t.Fatalf("len(s) = %d, want 1", len(s))
	}
	if got := s[:2][1]; got != 42 {
		t.Fatalf("hidden element = %d, want 42 (written into shared array)", got)
	}
}

// A small sub-slice keeps the whole backing array reachable.
func TestSubsliceRetainsWholeArray(t *testing.T) {
	big := make([]byte, 1<<20)
	small := big[:16]
	if cap(small) != 1<<20 {
		t.Fatalf("cap(small) = %d, want %d", cap(small), 1<<20)
	}
	detached := slices.Clone(small)
	if cap(detached) >= 1<<20 {
		t.Fatalf("clone cap = %d, expected a small array", cap(detached))
	}
}

func BenchmarkAppendNoPrealloc(b *testing.B) {
	for b.Loop() {
		var s []int
		for i := range 10_000 {
			s = append(s, i)
		}
	}
}

func BenchmarkAppendPrealloc(b *testing.B) {
	for b.Loop() {
		s := make([]int, 0, 10_000)
		for i := range 10_000 {
			s = append(s, i)
		}
	}
}
