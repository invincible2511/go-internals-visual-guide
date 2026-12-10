package main

import "testing"

func TestSameShapeSharesCode(t *testing.T) {
	if entry[int]() != entry[MyInt]() {
		t.Error("int and MyInt have the same underlying type, want one compiled body")
	}
	if entry[*int]() != entry[*string]() || entry[*int]() != entry[*Point]() {
		t.Error("all pointer types share one shape, want one compiled body")
	}
}

func TestDifferentShapesGetOwnCode(t *testing.T) {
	pairs := map[string][2]uintptr{
		"int/int64":      {entry[int](), entry[int64]()},
		"int/float64":    {entry[int](), entry[float64]()},
		"int/*int":       {entry[int](), entry[*int]()},
		"string/[]int":   {entry[string](), entry[[]int]()},
		"[]int/[]string": {entry[[]int](), entry[[]string]()},
		"string/*string": {entry[string](), entry[*string]()},
		"map/chan":       {entry[map[string]int](), entry[chan int]()},
		"chan/func":      {entry[chan int](), entry[func()]()},
	}
	for name, p := range pairs {
		if p[0] == p[1] {
			t.Errorf("%s: want separate compiled bodies", name)
		}
	}
}

func TestSharedBodyKeepsRealTypes(t *testing.T) {
	if got := typeName(MyInt(1)); got != "main.MyInt" {
		t.Errorf("typeName(MyInt) = %q", got)
	}
	if got := typeName(1); got != "int" {
		t.Errorf("typeName(int) = %q", got)
	}
	if typeName(&Point{}) != "*main.Point" || typeName(new(string)) != "*string" {
		t.Error("pointer type arguments lost their identity")
	}
}

func TestSharedBodyDispatchesMethodsThroughDictionary(t *testing.T) {
	if entry[Celsius]() != entry[Fahrenheit]() {
		t.Fatal("Celsius and Fahrenheit should share a body for this test to mean anything")
	}
	if got := show(Celsius(20)); got != "20 C" {
		t.Errorf("show(Celsius) = %q", got)
	}
	if got := show(Fahrenheit(68)); got != "68 F" {
		t.Errorf("show(Fahrenheit) = %q", got)
	}
}

func TestSharingGroups(t *testing.T) {
	var ptrs []string
	for _, g := range sharing() {
		for _, n := range g {
			if n == "*int" {
				ptrs = g
			}
		}
	}
	want := map[string]bool{"*int": true, "*string": true, "*Point": true}
	if len(ptrs) != len(want) {
		t.Fatalf("pointer shape group = %v", ptrs)
	}
	for _, n := range ptrs {
		if !want[n] {
			t.Errorf("unexpected %q in pointer shape group %v", n, ptrs)
		}
	}
}
