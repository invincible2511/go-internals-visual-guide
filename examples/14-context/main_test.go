package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCancelPropagatesToDescendants(t *testing.T) {
	root, cancel := context.WithCancel(context.Background())
	child, c1 := context.WithCancel(root)
	defer c1()
	grand, c2 := context.WithCancel(child)
	defer c2()
	cancel()
	<-grand.Done()
	if !errors.Is(child.Err(), context.Canceled) || !errors.Is(grand.Err(), context.Canceled) {
		t.Fatal("descendants must be canceled with context.Canceled")
	}
}

func TestChildCancelDoesNotAffectParent(t *testing.T) {
	root, cancel := context.WithCancel(context.Background())
	defer cancel()
	child, cancelChild := context.WithCancel(root)
	cancelChild()
	if root.Err() != nil {
		t.Fatal("parent must stay live")
	}
	if child.Err() == nil {
		t.Fatal("child must be canceled")
	}
}

func TestCancelCause(t *testing.T) {
	root, cancel := context.WithCancelCause(context.Background())
	child, c := context.WithCancel(root)
	defer c()
	cancel(errShutdown)
	if !errors.Is(context.Cause(child), errShutdown) {
		t.Fatalf("cause = %v", context.Cause(child))
	}
	if child.Err() != context.Canceled {
		t.Fatalf("err = %v", child.Err())
	}
}

func TestChildOfCanceledParentIsCanceledAtOnce(t *testing.T) {
	root, cancel := context.WithCancel(context.Background())
	cancel()
	child, c := context.WithCancel(root)
	defer c()
	if child.Err() == nil {
		t.Fatal("child created under canceled parent must already be canceled")
	}
}

func TestPastDeadline(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Hour))
	defer cancel()
	if ctx.Err() != context.DeadlineExceeded {
		t.Fatalf("err = %v", ctx.Err())
	}
}

func TestAfterFuncRunsOnceAndStopPrevents(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ran := make(chan struct{})
	context.AfterFunc(ctx, func() { close(ran) })
	cancel()
	<-ran

	ctx2, cancel2 := context.WithCancel(context.Background())
	called := make(chan struct{}, 1)
	stop := context.AfterFunc(ctx2, func() { called <- struct{}{} })
	if !stop() {
		t.Fatal("stop must report it prevented the call")
	}
	cancel2()
	select {
	case <-called:
		t.Fatal("stopped AfterFunc must not run")
	default:
	}
}

func TestDoneIsStableChannel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if ctx.Done() != ctx.Done() {
		t.Fatal("Done must return the same channel each call")
	}
	if context.Background().Done() != nil {
		t.Fatal("Background has a nil Done channel")
	}
}
