//go:build racedemo

// This file contains deliberate data races. It only builds with the racedemo
// tag, so `go test ./...` and CI never see it. Run it with:
//
//	go test -race -tags racedemo -run Racy ./examples/08-memory-model
//
// The race detector reports "WARNING: DATA RACE" and the test fails.
package main

import (
	"sync"
	"testing"
)

// Plain increments from several goroutines: a read-modify-write with no
// synchronization. Increments can be lost, and the program has a data race
// whether or not any are lost on a given run.
func TestRacyCounter(t *testing.T) {
	var n int
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 1000 {
				n++
			}
		})
	}
	wg.Wait()
	t.Logf("n = %d (4000 expected if nothing was lost)", n)
}

// A boolean flag is not a synchronization primitive. Nothing orders the
// write of msg before the read, even if the reader sees ready == true.
// Without -race the compiler may also hoist the load of ready out of the
// loop, so the loop can spin forever.
func TestRacyFlagPublication(t *testing.T) {
	var msg string
	var ready bool
	go func() {
		msg = "hello"
		ready = true
	}()
	for !ready {
	}
	t.Log(msg)
}
