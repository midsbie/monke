package tools

import (
	"reflect"
	"testing"
)

func TestArgs_Has(t *testing.T) {
	args := NewArgs(map[string]any{"foo": "bar"})
	if !args.Has("foo") {
		t.Error("Has('foo') should be true")
	}
	if args.Has("bar") {
		t.Error("Has('bar') should be false")
	}
}

func TestArgs_String(t *testing.T) {
	args := NewArgs(map[string]any{"foo": "bar", "baz": 123})
	if got := args.String("foo", "default"); got != "bar" {
		t.Errorf("String('foo') = %q, want 'bar'", got)
	}
	if got := args.String("baz", "default"); got != "default" {
		t.Errorf("String('baz') = %q, want 'default'", got)
	}
	if got := args.String("qux", "default"); got != "default" {
		t.Errorf("String('qux') = %q, want 'default'", got)
	}
}

func TestArgs_RequiredString(t *testing.T) {
	args := NewArgs(map[string]any{"foo": "bar", "baz": ""})
	if got, err := args.RequiredString("foo"); err != nil || got != "bar" {
		t.Errorf("RequiredString('foo') = %q, %v; want 'bar', nil", got, err)
	}
	if _, err := args.RequiredString("baz"); err == nil {
		t.Error("RequiredString('baz') with empty value should return an error")
	}
	if _, err := args.RequiredString("qux"); err == nil {
		t.Error("RequiredString('qux') for missing key should return an error")
	}
}

func TestArgs_Bool(t *testing.T) {
	args := NewArgs(map[string]any{"foo": true, "bar": "not a bool"})
	if got := args.Bool("foo", false); got != true {
		t.Errorf("Bool('foo') = %v, want true", got)
	}
	if got := args.Bool("bar", true); got != true {
		t.Errorf("Bool('bar') = %v, want true (default)", got)
	}
	if got := args.Bool("baz", true); got != true {
		t.Errorf("Bool('baz') = %v, want true (default)", got)
	}
}

func TestArgs_Int(t *testing.T) {
	args := NewArgs(map[string]any{"foo": 123, "bar": 45.6, "baz": "not a number"})
	if got := args.Int("foo", 0); got != 123 {
		t.Errorf("Int('foo') = %d, want 123", got)
	}
	if got := args.Int("bar", 0); got != 45 {
		t.Errorf("Int('bar') = %d, want 45", got)
	}
	if got := args.Int("baz", 99); got != 99 {
		t.Errorf("Int('baz') = %d, want 99 (default)", got)
	}
	if got := args.Int("qux", 99); got != 99 {
		t.Errorf("Int('qux') = %d, want 99 (default)", got)
	}
}

func TestArgs_IntPtr(t *testing.T) {
	args := NewArgs(map[string]any{"foo": 123, "bar": 45.6})
	if ptr := args.IntPtr("foo"); ptr == nil || *ptr != 123 {
		t.Errorf("IntPtr('foo') did not return 123")
	}
	if ptr := args.IntPtr("bar"); ptr == nil || *ptr != 45 {
		t.Errorf("IntPtr('bar') did not return 45")
	}
	if ptr := args.IntPtr("baz"); ptr != nil {
		t.Errorf("IntPtr('baz') should be nil")
	}
}

func TestArgs_StringSlice(t *testing.T) {
	slice := []any{"a", "b", 1}
	args := NewArgs(map[string]any{"foo": slice})
	want := []string{"a", "b"}
	if got := args.StringSlice("foo", nil); !reflect.DeepEqual(got, want) {
		t.Errorf("StringSlice('foo') = %v, want %v", got, want)
	}
	if got := args.StringSlice("bar", []string{"default"}); !reflect.DeepEqual(got, []string{"default"}) {
		t.Errorf("StringSlice('bar') should return default")
	}
}

func TestArgs_Argv(t *testing.T) {
	argv := map[string]any{"items": []any{"cmd", "-arg1", "val1"}}
	args := NewArgs(map[string]any{"command": argv})

	got, ok := args.Argv("command")
	if !ok {
		t.Fatal("Argv('command') should return true")
	}
	want := []string{"cmd", "-arg1", "val1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Argv('command') = %v, want %v", got, want)
	}

	_, ok = args.Argv("nonexistent")
	if ok {
		t.Error("Argv('nonexistent') should return false")
	}
}

func TestArgs_StringMap(t *testing.T) {
	smap := map[string]any{"key1": "val1", "key2": 123}
	args := NewArgs(map[string]any{"data": smap})

	got := args.StringMap("data")
	want := map[string]string{"key1": "val1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("StringMap('data') = %v, want %v", got, want)
	}

	got = args.StringMap("nonexistent")
	if len(got) != 0 {
		t.Errorf("StringMap('nonexistent') should be empty map")
	}
}

func TestArgs_ObjectSlice(t *testing.T) {
	objSlice := []any{
		map[string]any{"a": 1},
		"not an object",
		map[string]any{"b": 2},
	}
	args := NewArgs(map[string]any{"items": objSlice})

	got := args.ObjectSlice("items")
	want := []map[string]any{
		{"a": 1},
		{"b": 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ObjectSlice('items') = %v, want %v", got, want)
	}

	got = args.ObjectSlice("nonexistent")
	if got != nil {
		t.Errorf("ObjectSlice('nonexistent') should be nil")
	}
}
