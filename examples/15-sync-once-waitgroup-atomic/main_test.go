package main

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestOnceRunsOnce(t *testing.T) {
	if got := initOnce(50); got != 1 {
		t.Fatalf("runs = %d, want 1", got)
	}
}

func TestOnceWaitersSeeInitialisedValue(t *testing.T) {
	var once sync.Once
	var v int
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			once.Do(func() { v = 42 })
			if v != 42 {
				t.Errorf("v = %d after Do returned", v)
			}
		}()
	}
	wg.Wait()
}

func TestOnceDoesNotRetryAfterPanic(t *testing.T) {
	var once sync.Once
	n := 0
	func() {
		defer func() { _ = recover() }()
		once.Do(func() { n++; panic("boom") })
	}()
	once.Do(func() { n++ })
	if n != 1 {
		t.Fatalf("n = %d, want 1", n)
	}
}

func TestAtomicCounter(t *testing.T) {
	if got := countTo(200); got != 200 {
		t.Fatalf("got %d, want 200", got)
	}
}

func TestWaitGroupNegativePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic for negative counter")
		}
	}()
	var wg sync.WaitGroup
	wg.Done()
}

func TestWaitGroupReuseAfterWait(t *testing.T) {
	var wg sync.WaitGroup
	var n atomic.Int32
	for round := 0; round < 3; round++ {
		wg.Add(1)
		go func() { defer wg.Done(); n.Add(1) }()
		wg.Wait()
	}
	if n.Load() != 3 {
		t.Fatalf("n = %d, want 3", n.Load())
	}
}

func TestCompareAndSwap(t *testing.T) {
	var b atomic.Bool
	if !b.CompareAndSwap(false, true) || b.CompareAndSwap(false, true) {
		t.Fatal("CAS semantics wrong")
	}
}

func TestPointerSwap(t *testing.T) {
	var p atomic.Pointer[config]
	p.Store(&config{"a"})
	if old := p.Swap(&config{"b"}); old.name != "a" || p.Load().name != "b" {
		t.Fatal("swap wrong")
	}
}
