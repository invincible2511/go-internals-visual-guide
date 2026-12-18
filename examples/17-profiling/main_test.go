package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"runtime"
	"runtime/pprof"
	"strings"
	"sync"
	"testing"
)

func TestHeapProfileSeesAllocSiteAtRateOne(t *testing.T) {
	old := runtime.MemProfileRate
	runtime.MemProfileRate = 1
	defer func() { runtime.MemProfileRate = old }()
	AllocSite(10)
	if !heapHas("AllocSite") {
		t.Fatal("AllocSite missing from heap profile at MemProfileRate=1")
	}
}

func TestHeapProfileCountsEveryAllocationAtRateOne(t *testing.T) {
	old := runtime.MemProfileRate
	runtime.MemProfileRate = 1
	defer func() { runtime.MemProfileRate = old }()
	AllocSite(50)
	runtime.GC()
	n, _ := runtime.MemProfile(nil, true)
	recs := make([]runtime.MemProfileRecord, n+50)
	n, _ = runtime.MemProfile(recs, true)
	var objs int64
	for _, r := range recs[:n] {
		frames := runtime.CallersFrames(r.Stack())
		f, _ := frames.Next()
		if strings.Contains(f.Function, "AllocSite") {
			objs += r.AllocObjects
		}
	}
	if objs < 50 {
		t.Fatalf("AllocObjects = %d, want at least 50", objs)
	}
}

func TestBlockAndMutexProfiles(t *testing.T) {
	runtime.SetBlockProfileRate(1)
	runtime.SetMutexProfileFraction(1)
	defer runtime.SetBlockProfileRate(0)
	defer runtime.SetMutexProfileFraction(0)

	var mu sync.Mutex
	mu.Lock()
	done := make(chan struct{})
	go func() {
		mu.Lock()
		mu.Unlock()
		close(done)
	}()
	// Wait until the goroutine is parked on the mutex, without timing.
	for !strings.Contains(GoroutineProfileText(), "sync.Mutex.Lock") {
		runtime.Gosched()
	}
	mu.Unlock()
	<-done

	bn, _ := runtime.BlockProfile(nil)
	if bn == 0 {
		t.Fatal("block profile is empty")
	}
	mn, _ := runtime.MutexProfile(nil)
	if mn == 0 {
		t.Fatal("mutex profile is empty")
	}
}

func TestMutexProfileOffByDefault(t *testing.T) {
	if got := runtime.SetMutexProfileFraction(-1); got != 0 {
		t.Fatalf("mutex fraction = %d, want 0", got)
	}
}

func TestGoroutineProfileCountsParkedGoroutines(t *testing.T) {
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() { defer wg.Done(); <-stop }()
	}
	defer func() { close(stop); wg.Wait() }()
	for !strings.Contains(GoroutineProfileText(), "chan receive") {
		runtime.Gosched()
	}
	if p := pprof.Lookup("goroutine"); p.Count() < 4 {
		t.Fatalf("goroutine count = %d, want at least 4", p.Count())
	}
}

func TestProfileFormatIsGzippedProtobuf(t *testing.T) {
	var buf bytes.Buffer
	if err := pprof.Lookup("heap").WriteTo(&buf, 0); err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(&buf)
	if err != nil {
		t.Fatalf("debug=0 output is not gzip: %v", err)
	}
	raw, err := io.ReadAll(zr)
	if err != nil || len(raw) == 0 {
		t.Fatalf("empty or unreadable protobuf: %v", err)
	}
	// The string table holds sample type names as plain text.
	if !bytes.Contains(raw, []byte("alloc_space")) {
		t.Fatal("string table lacks alloc_space")
	}
}
