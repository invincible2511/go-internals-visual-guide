package main

import (
	"strings"
	"testing"
	"unsafe"
)

func TestLayout(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("layout numbers assume a 64-bit platform")
	}
	if got := unsafe.Sizeof(Padded{}); got != 24 {
		t.Errorf("Padded size = %d, want 24", got)
	}
	if got := unsafe.Sizeof(Packed{}); got != 16 {
		t.Errorf("Packed size = %d, want 16", got)
	}
	var p Padded
	if got := unsafe.Offsetof(p.B); got != 8 {
		t.Errorf("Offsetof(B) = %d, want 8", got)
	}
	if got := unsafe.Offsetof(p.C); got != 16 {
		t.Errorf("Offsetof(C) = %d, want 16", got)
	}
	if got := unsafe.Alignof(p); got != 8 {
		t.Errorf("Alignof = %d, want 8", got)
	}
}

func TestPointerArithmetic(t *testing.T) {
	arr := [3]int32{10, 20, 30}
	p := unsafe.Pointer(&arr[0])
	second := (*int32)(unsafe.Add(p, unsafe.Sizeof(arr[0])))
	if *second != 20 {
		t.Errorf("got %d, want 20", *second)
	}
}

func TestReinterpret(t *testing.T) {
	f := 1.0
	bits := *(*uint64)(unsafe.Pointer(&f))
	if bits != 0x3FF0000000000000 {
		t.Errorf("bits = %#x", bits)
	}
}

func TestBytesToStringSharesMemory(t *testing.T) {
	b := []byte("hello")
	s := BytesToString(b)
	if unsafe.StringData(s) != unsafe.SliceData(b) {
		t.Error("data pointers differ")
	}
	b[0] = 'j'
	if s != "jello" {
		t.Errorf("s = %q, want jello (shared memory)", s)
	}
}

func TestStringToBytesSharesMemory(t *testing.T) {
	s := strings.Repeat("x", 5)
	b := StringToBytes(s)
	if unsafe.SliceData(b) != unsafe.StringData(s) || len(b) != 5 {
		t.Error("expected shared data and length 5")
	}
}

func TestSafeConversionCopies(t *testing.T) {
	s := strings.Repeat("x", 100)
	b := []byte(s)
	b[0] = 'y'
	if s[0] != 'x' {
		t.Error("[]byte(s) must not alias a string that is still in use")
	}
}

func TestCompilerAvoidsCopyInMapLookup(t *testing.T) {
	m := map[string]int{"key": 1}
	buf := []byte("key")
	allocs := testing.AllocsPerRun(100, func() {
		if m[string(buf)] != 1 {
			t.Fatal("lookup failed")
		}
	})
	if allocs != 0 {
		t.Errorf("allocs = %v, want 0", allocs)
	}
}
