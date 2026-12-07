package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Growing the stack copies it to a new block of memory, so the address of a
// local changes. The pointer passed down the recursion was adjusted on every
// copy: the write at the deepest level still lands in the original variable.
func TestStackGrowthMovesLocalsAndAdjustsPointers(t *testing.T) {
	p := growDemo(100_000)
	t.Logf("stack copied %d times, %#x -> %#x", p.copies, p.first, p.last)
	if p.copies == 0 || p.first == p.last {
		t.Fatal("expected the stack to be copied at least once")
	}
	if p.x != 42 {
		t.Fatalf("x = %d, want 42: the write through the adjusted pointer was lost", p.x)
	}
}

// A goroutine that uses less than a quarter of its stack gets a stack half
// the size when the GC scans it, which is another copy.
func TestGCShrinksAnIdleLargeStack(t *testing.T) {
	before, after := shrinkDemo(100_000)
	t.Logf("%#x -> %#x", before, after)
	if before == after {
		t.Fatal("expected the stack to move when the GC shrank it")
	}
}

func TestStartingStackSizeIsAtLeastTheMinimum(t *testing.T) {
	// stackMin in runtime/stack.go is 2048 bytes on every platform.
	if got := startingStackSize(); got < 2048 {
		t.Fatalf("starting stack size = %d, want at least 2048", got)
	}
}

// Running out of stack is a fatal error, not a panic: the deferred recover in
// overflow never runs. The crash happens in a child process so the test
// binary itself survives.
func TestStackOverflowIsFatal(t *testing.T) {
	if os.Getenv("STACKS_OVERFLOW_CHILD") == "1" {
		overflow(1 << 20)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestStackOverflowIsFatal$")
	cmd.Env = append(os.Environ(), "STACKS_OVERFLOW_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("child exited normally, want a crash")
	}
	for _, want := range []string{
		"goroutine stack exceeds 1048576-byte limit",
		"fatal error: stack overflow",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("child output does not contain %q", want)
		}
	}
	if strings.Contains(string(out), "recovered") {
		t.Error("recover caught a stack overflow; it should not be able to")
	}
}
