// Command 13-mutex shows the shape of sync.Mutex with a toy version: one
// state word, a compare-and-swap fast path, and a semaphore to park waiters.
package main

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"
)

// Bit layout of the state word, the same idea as sync.Mutex: low bits are
// flags, the rest counts waiters.
const (
	locked      int32 = 1
	waiterShift       = 3
	waiter      int32 = 1 << waiterShift
)

// Toy is a simplified mutex. It has no spinning, no woken flag and no
// starvation mode; those are described in the chapter.
type Toy struct {
	state int32
	sema  chan struct{}
}

func NewToy() *Toy { return &Toy{sema: make(chan struct{})} }

// Waiters returns how many goroutines are parked.
func (m *Toy) Waiters() int { return int(atomic.LoadInt32(&m.state) >> waiterShift) }

// State returns the raw state word.
func (m *Toy) State() int32 { return atomic.LoadInt32(&m.state) }

func (m *Toy) Lock() {
	if atomic.CompareAndSwapInt32(&m.state, 0, locked) { // fast path
		return
	}
	for {
		old := atomic.LoadInt32(&m.state)
		if old&locked == 0 {
			if atomic.CompareAndSwapInt32(&m.state, old, old|locked) {
				return
			}
			continue
		}
		if atomic.CompareAndSwapInt32(&m.state, old, old+waiter) {
			<-m.sema // park until Unlock hands over a wake-up
		}
	}
}

func (m *Toy) Unlock() {
	for {
		old := atomic.LoadInt32(&m.state)
		if old&locked == 0 {
			panic("toy: unlock of unlocked mutex")
		}
		if old < waiter { // no waiters
			if atomic.CompareAndSwapInt32(&m.state, old, old&^locked) {
				return
			}
			continue
		}
		// Release the lock and take one waiter off the count, then wake it.
		if atomic.CompareAndSwapInt32(&m.state, old, (old-waiter)&^locked) {
			m.sema <- struct{}{}
			return
		}
	}
}

func main() {
	var mu sync.Mutex
	fmt.Println("sizeof(sync.Mutex) =", unsafe.Sizeof(mu), "bytes")
	fmt.Println("TryLock on free mutex:", mu.TryLock())
	fmt.Println("TryLock on held mutex:", mu.TryLock())
	mu.Unlock()

	t := NewToy()
	t.Lock()
	fmt.Println("toy state after Lock:", t.State())
	done := make(chan struct{})
	go func() { t.Lock(); close(done) }()
	for t.Waiters() == 0 {
		runtime.Gosched()
	}
	fmt.Println("toy state with one waiter:", t.State())
	t.Unlock()
	<-done
	fmt.Println("toy state after handoff:", t.State())
	t.Unlock()
	fmt.Println("toy state after final Unlock:", t.State())
}
