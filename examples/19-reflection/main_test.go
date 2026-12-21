package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestTypeIdentity(t *testing.T) {
	if reflect.TypeOf(User{}) != reflect.TypeOf(User{Name: "x"}) {
		t.Fatal("same type must give identical reflect.Type")
	}
	if reflect.TypeOf(&User{}).Elem() != reflect.TypeOf(User{}) {
		t.Fatal("Elem of *User must be User")
	}
	if reflect.TypeOf(User{}).Kind() != reflect.Struct {
		t.Fatal("kind must be struct")
	}
}

func TestTags(t *testing.T) {
	got := Tags(User{}, "json")
	want := map[string]string{"Name": "name", "Age": "age,omitempty"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if Tags(User{}, "db")["Name"] != "user_name" {
		t.Fatal("db tag missing")
	}
}

func TestSettability(t *testing.T) {
	u := User{Name: "Ada"}
	if reflect.ValueOf(u).Field(0).CanSet() {
		t.Fatal("field of a copy must not be settable")
	}
	if reflect.ValueOf(&u).Elem().Field(0).CanAddr() == false {
		t.Fatal("field via pointer must be addressable")
	}
	if err := SetField(u, "Name", "x"); err == nil {
		t.Fatal("expected error for non-pointer")
	}
	if err := SetField(&u, "Name", "Grace"); err != nil || u.Name != "Grace" {
		t.Fatalf("set failed: %v %q", err, u.Name)
	}
	if err := SetField(&u, "email", "x"); err == nil {
		t.Fatal("unexported field must not be settable")
	}
	if err := SetField(&u, "Age", "old"); err == nil {
		t.Fatal("type mismatch must fail")
	}
	if err := SetField(&u, "Nope", 1); err == nil {
		t.Fatal("missing field must fail")
	}
}

func TestMethodSets(t *testing.T) {
	out, err := CallMethod(User{Name: "Ada"}, "Greet", "Hi")
	if err != nil || out[0] != "Hi, Ada" {
		t.Fatalf("got %v %v", out, err)
	}
	if _, err := CallMethod(User{}, "Missing"); err == nil {
		t.Fatal("expected error")
	}
	if reflect.TypeOf(User{}).NumMethod() != 1 {
		t.Fatal("User has one exported method")
	}
}

func TestReflectionAllocates(t *testing.T) {
	u := User{Name: "Ada"}
	direct := testing.AllocsPerRun(100, func() { _ = u.Greet("Hi") })
	viaCall := testing.AllocsPerRun(100, func() { _, _ = CallMethod(u, "Greet", "Hi") })
	if viaCall <= direct {
		t.Fatalf("Call should allocate more: direct %v, call %v", direct, viaCall)
	}
}

func TestJSONUsesTags(t *testing.T) {
	b, err := json.Marshal(User{Name: "Ada", email: "hidden"})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"name":"Ada"}` {
		t.Fatalf("got %s", b)
	}
	var u User
	if err := json.Unmarshal([]byte(`{"name":"Bo","age":3}`), &u); err != nil || u.Name != "Bo" || u.Age != 3 {
		t.Fatalf("got %+v %v", u, err)
	}
}
