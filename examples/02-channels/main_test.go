package main

import (
	"testing"
)

func TestUnbufferedSendNeedsReceiver(t *testing.T) {
	ch := make(chan int)
	select {
	case ch <- 1:
		t.Fatal("send on an unbuffered channel with no receiver should not proceed")
	default:
	}
}

func TestReceiveFromClosedChannel(t *testing.T) {
	ch := make(chan int, 1)
	ch <- 7
	close(ch)

	if v, ok := <-ch; v != 7 || !ok {
		t.Fatalf("first receive = (%d, %v), want buffered value (7, true)", v, ok)
	}
	if v, ok := <-ch; v != 0 || ok {
		t.Fatalf("second receive = (%d, %v), want zero value (0, false)", v, ok)
	}
}

func TestSendOnClosedChannelPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic")
		}
	}()
	ch := make(chan int, 1)
	close(ch)
	ch <- 1
}

func TestCloseTwicePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic")
		}
	}()
	ch := make(chan int)
	close(ch)
	close(ch)
}

func TestNilChannelIsNeverReady(t *testing.T) {
	var ch chan int
	select {
	case <-ch:
		t.Fatal("receive from nil channel proceeded")
	case ch <- 1:
		t.Fatal("send to nil channel proceeded")
	default:
	}
}

// When several cases are ready, select picks one uniformly at random.
// Source order does not give priority.
func TestSelectChoosesRandomlyAmongReadyCases(t *testing.T) {
	a := make(chan int, 1)
	b := make(chan int, 1)
	const rounds = 10_000
	var fromA, fromB int
	for range rounds {
		a <- 1
		b <- 1
		select {
		case <-a:
			fromA++
			<-b
		case <-b:
			fromB++
			<-a
		}
	}
	// Each side should win roughly half the time. The bound is loose enough
	// that a correct implementation essentially never fails it.
	if fromA < rounds/4 || fromB < rounds/4 {
		t.Fatalf("a=%d b=%d: select looks biased", fromA, fromB)
	}
	t.Logf("a=%d b=%d", fromA, fromB)
}

func TestRangeStopsAtClose(t *testing.T) {
	ch := make(chan int, 3)
	ch <- 1
	ch <- 2
	ch <- 3
	close(ch)
	sum := 0
	for v := range ch {
		sum += v
	}
	if sum != 6 {
		t.Fatalf("sum = %d, want 6", sum)
	}
}
