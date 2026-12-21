// Command 19-reflection shows reflect.Type, addressability and struct tags.
package main

import (
	"fmt"
	"reflect"
	"strings"
)

// User is the sample type used by the example and its tests.
type User struct {
	Name  string `json:"name" db:"user_name"`
	Age   int    `json:"age,omitempty"`
	email string
}

// Greet is an exported method, so it is in User's method set.
func (u User) Greet(greeting string) string { return greeting + ", " + u.Name }

// Tags returns the value of a struct tag key for each exported field.
func Tags(v any, key string) map[string]string {
	out := map[string]string{}
	t := reflect.TypeOf(v)
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		if tag, ok := f.Tag.Lookup(key); ok {
			out[f.Name] = tag
		}
	}
	return out
}

// SetField sets an exported field by name. It needs a pointer to a struct,
// because only then is the field addressable and settable.
func SetField(ptr any, name string, value any) error {
	v := reflect.ValueOf(ptr)
	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("need pointer to struct, got %s", v.Type())
	}
	f := v.Elem().FieldByName(name)
	if !f.IsValid() {
		return fmt.Errorf("no field %q", name)
	}
	if !f.CanSet() {
		return fmt.Errorf("field %q cannot be set", name)
	}
	nv := reflect.ValueOf(value)
	if !nv.Type().AssignableTo(f.Type()) {
		return fmt.Errorf("cannot assign %s to %s", nv.Type(), f.Type())
	}
	f.Set(nv)
	return nil
}

// CallMethod calls an exported method by name with the given arguments.
func CallMethod(v any, name string, args ...any) ([]any, error) {
	m := reflect.ValueOf(v).MethodByName(name)
	if !m.IsValid() {
		return nil, fmt.Errorf("no method %q", name)
	}
	in := make([]reflect.Value, len(args))
	for i, a := range args {
		in[i] = reflect.ValueOf(a)
	}
	var out []any
	for _, r := range m.Call(in) {
		out = append(out, r.Interface())
	}
	return out, nil
}

func main() {
	u := User{Name: "Ada", Age: 36}
	fmt.Println(Tags(u, "json")["Name"])
	fmt.Println(SetField(u, "Name", "x"))
	fmt.Println(SetField(&u, "Name", "Grace"), u.Name)
	fmt.Println(SetField(&u, "email", "a@b.c"))
	res, _ := CallMethod(u, "Greet", "Hello")
	fmt.Println(strings.Join([]string{res[0].(string)}, ""))
}
