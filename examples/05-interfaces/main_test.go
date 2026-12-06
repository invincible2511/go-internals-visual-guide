package main

import (
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestTypedNilIsNotNilInterface(t *testing.T) {
	if err := findBuggy("present"); err == nil {
		t.Fatal("expected the buggy version to return a non-nil interface")
	} else if !reflect.ValueOf(err).IsNil() {
		t.Fatal("the pointer inside the interface should be nil")
	}
	if err := findFixed("present"); err != nil {
		t.Fatalf("fixed version returned %v", err)
	}
}

// Interface equality compares dynamic types first, then values.
func TestInterfaceEquality(t *testing.T) {
	var a, b any = int32(1), int64(1)
	if a == b {
		t.Fatal("same number, different dynamic types: must not be equal")
	}
	var c, d any = int64(1), int64(1)
	if c != d {
		t.Fatal("same type and value: must be equal")
	}
}

// Comparing interfaces that hold uncomparable values compiles but panics.
func TestComparingUncomparableDynamicTypesPanics(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected a runtime panic")
		}
		if !strings.Contains(fmt.Sprint(r), "uncomparable") {
			t.Fatalf("unexpected panic: %v", r)
		}
	}()
	var a, b any = []int{1}, []int{1}
	_ = a == b
}

func TestTypeAssertionForms(t *testing.T) {
	var r io.Reader = strings.NewReader("x")

	if _, ok := r.(io.Writer); ok {
		t.Fatal("*strings.Reader does not implement io.Writer")
	}
	if _, ok := r.(io.ByteReader); !ok {
		t.Fatal("*strings.Reader implements io.ByteReader")
	}

	defer func() {
		if recover() == nil {
			t.Fatal("single-result assertion to a wrong type should panic")
		}
	}()
	_ = r.(io.Writer)
}

// Methods on a value receiver are in the method set of both T and *T;
// methods on a pointer receiver only in *T's.
type counter struct{ n int }

func (c *counter) Inc()      { c.n++ }
func (c counter) Value() int { return c.n }

type incrementer interface{ Inc() }
type valuer interface{ Value() int }

func TestMethodSets(t *testing.T) {
	var _ valuer = counter{}
	var _ valuer = &counter{}
	var _ incrementer = &counter{}
	// var _ incrementer = counter{} // does not compile: Inc has a pointer receiver

	if _, ok := any(counter{}).(incrementer); ok {
		t.Fatal("counter (value) should not satisfy incrementer")
	}
}
