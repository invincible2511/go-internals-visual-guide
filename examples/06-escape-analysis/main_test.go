package main

import "testing"

// testing.AllocsPerRun counts heap allocations, which makes escape analysis
// decisions observable without reading compiler output.
func TestAllocations(t *testing.T) {
	var sinkInt int
	var sinkPtr *point
	tests := []struct {
		name string
		want float64
		fn   func()
	}{
		{"value return", 0, func() { sinkInt = newPointValue(1, 2).X }},
		{"pointer return", 1, func() { sinkPtr = newPointPtr(1, 2) }},
		{"pointer used locally", 0, func() { sinkInt = sumViaPointer(1, 2) }},
		{"constant-size make", 0, func() { sinkInt = sumFixed() }},
		{"dynamic-size make, large n", 1, func() { sinkInt = sumDynamic(1000) }},
		// Go 1.25: a non-escaping make with a run-time size can use a small
		// (32-byte) stack buffer when the requested size fits in it.
		{"dynamic-size make, small n", 0, func() { sinkInt = sumDynamic(4) }},
		{"store to global", 1, func() { storeGlobal(1, 2) }},
		// Two objects: the captured variable n and the closure itself.
		{"escaping closure", 2, func() { sinkInt = makeCounter()() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := testing.AllocsPerRun(100, tt.fn); got != tt.want {
				t.Errorf("allocs per run = %v, want %v", got, tt.want)
			}
		})
	}
	_, _ = sinkInt, sinkPtr
}

func BenchmarkValue(b *testing.B) {
	var s point
	for b.Loop() {
		s = newPointValue(1, 2)
	}
	_ = s
}

func BenchmarkPointer(b *testing.B) {
	var s *point
	for b.Loop() {
		s = newPointPtr(1, 2)
	}
	_ = s
}
