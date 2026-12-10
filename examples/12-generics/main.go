// Generics: one compiled body per GC shape, plus a dictionary per type
// argument list.
package main

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
)

type MyInt int

type Celsius int
type Fahrenheit int

func (c Celsius) String() string    { return fmt.Sprintf("%d C", int(c)) }
func (f Fahrenheit) String() string { return fmt.Sprintf("%d F", int(f)) }

type Point struct{ X, Y int }

// entry returns the address of the compiled code that is running. All type
// arguments with the same GC shape run the same compiled body, so they
// report the same address.
//
//go:noinline
func entry[T any]() uintptr {
	pc, _, _, _ := runtime.Caller(0)
	return runtime.FuncForPC(pc).Entry()
}

// typeName shows that the shared body still knows the real type argument:
// it reads the type from the dictionary when it converts v to an interface.
//
//go:noinline
func typeName[T any](v T) string {
	return fmt.Sprintf("%T", v)
}

// show calls a method through the constraint. The shared body finds the
// method in the dictionary.
//
//go:noinline
func show[T fmt.Stringer](v T) string {
	return v.String()
}

// sharing groups type names by the compiled body they run.
func sharing() [][]string {
	by := map[uintptr][]string{}
	add := func(name string, e uintptr) { by[e] = append(by[e], name) }
	add("int", entry[int]())
	add("MyInt", entry[MyInt]())
	add("int64", entry[int64]())
	add("float64", entry[float64]())
	add("string", entry[string]())
	add("[]int", entry[[]int]())
	add("[]string", entry[[]string]())
	add("*int", entry[*int]())
	add("*string", entry[*string]())
	add("*Point", entry[*Point]())
	add("map[string]int", entry[map[string]int]())
	add("chan int", entry[chan int]())
	add("func()", entry[func()]())

	var groups [][]string
	for _, g := range by {
		sort.Strings(g)
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i][0] < groups[j][0] })
	return groups
}

func main() {
	fmt.Println("compiled bodies of entry[T] and the type arguments that share each one:")
	for _, g := range sharing() {
		fmt.Printf("  %s\n", strings.Join(g, ", "))
	}
	fmt.Println("one body, correct types:", typeName(1), typeName(MyInt(1)), typeName(&Point{}), typeName(new(string)))
	fmt.Println("one body, correct methods:", show(Celsius(20)), show(Fahrenheit(68)))
}
