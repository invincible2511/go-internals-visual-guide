// Command interfaces shows that an interface value is a (type, value) pair,
// and why an interface holding a nil pointer is not itself nil.
package main

import (
	"errors"
	"fmt"
	"unsafe"
)

type NotFoundError struct{ Key string }

func (e *NotFoundError) Error() string { return "not found: " + e.Key }

// findBuggy returns a typed nil pointer through the error interface.
// The caller's err != nil check is then true even though nothing failed.
func findBuggy(key string) error {
	var err *NotFoundError
	if key == "missing" {
		err = &NotFoundError{Key: key}
	}
	return err
}

// findFixed returns an untyped nil on success.
func findFixed(key string) error {
	if key == "missing" {
		return &NotFoundError{Key: key}
	}
	return nil
}

// eface mirrors the runtime's layout for an empty interface. Reading it with
// unsafe is for illustration only and is not something to do in real code.
type eface struct {
	typ  unsafe.Pointer
	data unsafe.Pointer
}

func words(v any) eface { return *(*eface)(unsafe.Pointer(&v)) }

func main() {
	err := findBuggy("present")
	fmt.Printf("findBuggy: err == nil? %v, dynamic type %T, value %v\n", err == nil, err, err)

	err = findFixed("present")
	fmt.Printf("findFixed: err == nil? %v\n", err == nil)

	var p *NotFoundError
	var a any = p
	var b any
	fmt.Printf("any(nil *T): type word set=%v, data word set=%v\n", words(a).typ != nil, words(a).data != nil)
	fmt.Printf("any(nil):    type word set=%v, data word set=%v\n", words(b).typ != nil, words(b).data != nil)

	var target *NotFoundError
	if errors.As(findFixed("missing"), &target) {
		fmt.Println("errors.As found key:", target.Key)
	}
}
