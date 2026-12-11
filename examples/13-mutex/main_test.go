package main

import (
	"runtime"
	"sync"
	"testing"
	"unsafe"
)

func TestRealMutexIsOneStateWordAndSema(t *testing.T) {
	var mu sync.Mutex
	if got := unsafe.Sizeof(mu); got != 8 {
		t.Errorf("sizeof(sync.Mutex) = %d, want 8 (state + sema)", got)
	}
}

func TestTryLock(t *testing.T) {
	var mu sync.Mutex
	if !mu.TryLock() {
		t.Fatal("TryLock on a free mutex must succeed")
	}
	if mu.TryLock() {
		t.Fatal("TryLock on a held mutex must fail")
	}
	mu.Unlock()
	if !mu.TryLock() {
		t.Fatal("TryLock after Unlock must succeed")
	}
}

func TestToyFastPathAndUnlock(t *testing.T) {
	m := NewToy()
	m.Lock()
	if m.State() != locked {
		t.Fatalf("state = %d, want %d", m.State(), locked)
	}
	m.Unlock()
	if m.State() != 0 {
		t.Fatalf("state = %d, want 0", m.State())
	}
}

func TestToyWaiterIsCountedAndHandedOff(t *testing.T) {
	m := NewToy()
	m.Lock()
	done := make(chan struct{})
	go func() { m.Lock(); close(done) }()
	for m.Waiters() == 0 {
		runtime.Gosched()
	}
	if m.State() != locked|waiter {
		t.Fatalf("state = %d, want locked plus one waiter (%d)", m.State(), locked|waiter)
	}
	m.Unlock()
	<-done
	if m.State() != locked {
		t.Fatalf("state = %d, want %d: waiter now holds the lock", m.State(), locked)
	}
	m.Unlock()
	if m.State() != 0 {
		t.Fatalf("state = %d, want 0", m.State())
	}
}

func TestToyMutualExclusion(t *testing.T) {
	m := NewToy()
	var wg sync.WaitGroup
	n := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				m.Lock()
				n++
				m.Unlock()
			}
		}()
	}
	wg.Wait()
	if n != 4000 {
		t.Fatalf("n = %d, want 4000", n)
	}
	if m.State() != 0 {
		t.Fatalf("state = %d, want 0", m.State())
	}
}

func TestRWMutexPendingWriterBlocksNewReaders(t *testing.T) {
	var rw sync.RWMutex
	rw.RLock()
	got := make(chan struct{})
	go func() { rw.Lock(); close(got) }()
	// The writer announces itself before it waits, so new readers fail
	// once it is pending. Loop until that happens; no timing is asserted.
	for rw.TryRLock() {
		rw.RUnlock()
		runtime.Gosched()
	}
	rw.RUnlock() // last reader leaves, writer proceeds
	<-got
	rw.Unlock()
}
