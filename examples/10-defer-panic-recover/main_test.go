package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const childEnv = "DEFERPANIC_CHILD"

// TestMain lets a test re-run this binary as a child process that crashes
// on purpose, so the test binary itself survives.
func TestMain(m *testing.M) {
	if mode := os.Getenv(childEnv); mode != "" {
		crashDemo(mode)
		os.Exit(0) // reached only if the demo failed to end the process
	}
	os.Exit(m.Run())
}

func TestDeferredCallsRunLastInFirstOut(t *testing.T) {
	if got, want := deferOrder(3), []int{2, 1, 0}; !slices.Equal(got, want) {
		t.Errorf("deferOrder(3) = %v, want %v", got, want)
	}
	if got, want := nineDefers(), []int{9, 8, 7, 6, 5, 4, 3, 2, 1}; !slices.Equal(got, want) {
		t.Errorf("nineDefers() = %v, want %v", got, want)
	}
}

func TestDeferredArgumentsAreEvaluatedAtTheDeferStatement(t *testing.T) {
	seen, final := argsEvaluatedEarly()
	if seen != 1 || final != 2 {
		t.Errorf("seen, final = %d, %d; want 1, 2", seen, final)
	}
}

func TestDeferredClosureCanChangeNamedResult(t *testing.T) {
	if got := double(21); got != 42 {
		t.Errorf("double(21) = %d, want 42", got)
	}
}

func TestRecoverTurnsRuntimeErrorIntoError(t *testing.T) {
	v, err := safeIndex([]int{1, 2, 3}, 1)
	if v != 2 || err != nil {
		t.Fatalf("safeIndex in range = %d, %v; want 2, nil", v, err)
	}
	_, err = safeIndex([]int{1, 2, 3}, 5)
	var re runtime.Error
	if !errors.As(err, &re) {
		t.Fatalf("err = %v, want a wrapped runtime.Error", err)
	}
}

// recover only stops a panic when a deferred function calls it directly.
func TestRecoverMustBeCalledDirectlyByTheDeferredFunction(t *testing.T) {
	tests := []struct {
		name string
		f    func()
		want any
	}{
		{"helper calls recover", helperRecovers, "helper did not stop me"},
		{"defer recover()", deferRecover, "defer recover() did not stop me"},
		{"no panic", func() {}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tryRecover(tt.f); got != tt.want {
				t.Errorf("outer recover got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPanicInDeferredCallReplacesThePanic(t *testing.T) {
	if got := nestedPanic(); got != "second" {
		t.Errorf("recover got %v, want second", got)
	}
}

// Since Go 1.21, recover in a panicking goroutine never returns nil.
func TestPanicNilIsRecoveredAsPanicNilError(t *testing.T) {
	r := tryRecover(func() { panic(nil) })
	if _, ok := r.(*runtime.PanicNilError); !ok {
		t.Errorf("recover got %T, want *runtime.PanicNilError", r)
	}
}

func TestGoexitRunsDeferredCallsButCannotBeRecovered(t *testing.T) {
	ran, recovered, continued := goexitDemo()
	if !ran {
		t.Error("deferred call did not run")
	}
	if recovered != nil {
		t.Errorf("recover returned %v during Goexit, want nil", recovered)
	}
	if continued {
		t.Error("code after runtime.Goexit ran")
	}
}

// runChild runs crashDemo(mode) in a child process and returns its combined
// output and exit code.
func runChild(t *testing.T, mode string) (string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), childEnv+"="+mode)
	out, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running child: %v", err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

func TestWaysToEndTheProcess(t *testing.T) {
	tests := []struct {
		mode     string
		wantCode int
		want     []string
	}{
		// Go 1.25 and later print a repanicked value once.
		{"repanic", 2, []string{"cleaning up after: boom", "panic: boom [recovered, repanicked]"}},
		{"goroutine", 2, []string{"panic: worker failed"}},
		{"fatal", 2, []string{"fatal error: sync: unlock of unlocked mutex"}},
		{"exit", 3, nil},
	}
	for _, tt := range tests {
		t.Run(tt.mode, func(t *testing.T) {
			out, code := runChild(t, tt.mode)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d\n%s", code, tt.wantCode, out)
			}
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("output does not contain %q\n%s", w, out)
				}
			}
			if strings.Contains(out, "never printed") {
				t.Errorf("a deferred call did its job; it should not have\n%s", out)
			}
		})
	}
}

func BenchmarkDirectCall(b *testing.B) {
	for b.Loop() {
		incDirect()
	}
}

func BenchmarkOpenCodedDefer(b *testing.B) {
	for b.Loop() {
		incDeferred()
	}
}

func BenchmarkDeferRecord(b *testing.B) {
	for b.Loop() {
		incDeferredInLoop()
	}
}
