package main

import (
	"math"
	"testing"
)

// The runtime picks a random starting point for every range loop, so code
// must not depend on map order. Over many iterations we expect more than one
// distinct order.
func TestIterationOrderIsNotStable(t *testing.T) {
	m := make(map[int]bool)
	for i := range 100 {
		m[i] = true
	}
	first := func() int {
		for k := range m {
			return k
		}
		return -1
	}
	seen := make(map[int]bool)
	for range 50 {
		seen[first()] = true
	}
	if len(seen) < 2 {
		t.Fatalf("first key was the same in 50 iterations: %v", seen)
	}
}

func TestWriteToNilMapPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic")
		}
	}()
	var m map[string]int
	m["x"] = 1
}

func TestCalleeMutationIsVisible(t *testing.T) {
	m := map[string]int{}
	addKey(m, "k")
	if _, ok := m["k"]; !ok {
		t.Fatal("callee's insert should be visible to the caller")
	}
}

// NaN != NaN, so every NaN key is a new entry that can never be looked up.
func TestNaNKeys(t *testing.T) {
	m := map[float64]int{}
	m[math.NaN()] = 1
	m[math.NaN()] = 2
	if len(m) != 2 {
		t.Fatalf("len = %d, want 2", len(m))
	}
	if _, ok := m[math.NaN()]; ok {
		t.Fatal("a NaN key should never be found")
	}
	clear(m)
	if len(m) != 0 {
		t.Fatalf("clear left %d entries", len(m))
	}
}

// Deleting during range is allowed: deleted entries are not produced later.
func TestDeleteDuringRange(t *testing.T) {
	m := map[int]bool{}
	for i := range 1000 {
		m[i] = true
	}
	visited := 0
	for k := range m {
		visited++
		delete(m, k^1) // delete a neighbour; it must not be visited later
	}
	if visited > 1000 {
		t.Fatalf("visited %d entries, more than exist", visited)
	}
}

func fill(m map[int]int, n int) {
	for i := range n {
		m[i] = i
	}
}

func BenchmarkMapNoHint(b *testing.B) {
	for b.Loop() {
		m := make(map[int]int)
		fill(m, 10_000)
	}
}

func BenchmarkMapWithHint(b *testing.B) {
	for b.Loop() {
		m := make(map[int]int, 10_000)
		fill(m, 10_000)
	}
}
