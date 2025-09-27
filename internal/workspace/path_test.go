package workspace

import (
	"path/filepath"
	"testing"
)

func TestPath_Rel_String(t *testing.T) {
	root := mustTempDir(t)
	ws, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	p, err := ws.Resolve(filepath.Join("a", "b", "c.txt"))
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	if got, want := p.Rel(), filepath.Join("a", "b", "c.txt"); got != want {
		t.Fatalf("Rel mismatch: got %q want %q", got, want)
	}

	if p.String() != p.Rel() {
		t.Fatalf("String should equal Rel; got %q want %q", p.String(), p.Rel())
	}
}

func TestPath_Equal(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	p1, err := ws.Resolve("x/y.txt")
	if err != nil {
		t.Fatal(err)
	}
	// Same target via a different textual path that resolves equivalently
	p2, err := ws.Resolve("x/./y.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !p1.Equal(p2) {
		t.Fatalf("paths should be equal: %v vs %v", p1, p2)
	}

	// Different path
	p3, err := ws.Resolve("x/z.txt")
	if err != nil {
		t.Fatal(err)
	}
	if p1.Equal(p3) {
		t.Fatalf("different paths reported equal: %v vs %v", p1, p3)
	}

	// Same absolute but different workspace pointers => not equal
	ws2, _ := New(root)
	p4, err := ws2.Resolve("x/y.txt")
	if err != nil {
		t.Fatal(err)
	}
	if p1.Equal(p4) {
		t.Fatalf("paths from different workspaces should not be equal")
	}
}

func TestPath_Join(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	base, err := ws.Resolve("dir")
	if err != nil {
		t.Fatal(err)
	}

	// No elements returns same path
	same, err := base.Join()
	if err != nil {
		t.Fatal(err)
	}
	if !same.Equal(base) {
		t.Fatalf("Join with no elems should return same path")
	}

	// Normal join and clean
	joined, err := base.Join("sub", ".", "x", "..", "y.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(ws.Root().Abs(), "dir", "sub", "y.txt")
	if joined.Abs() != want {
		t.Fatalf("Join result mismatch: got %q want %q", joined.Abs(), want)
	}

	// Attempt to escape root via Join should fail via Resolve
	if _, err := base.Join("..", "..", "outside.txt"); err == nil {
		t.Fatalf("expected error for escape attempt in Join")
	}

	// Joining ".." from a child should yield its parent (root here)
	child, _ := ws.Resolve("dir")
	up, err := child.Join("..")
	if err != nil {
		t.Fatal(err)
	}
	if !ws.IsRoot(up) {
		t.Fatalf("Join('..') from child should return root; got %q", up.Abs())
	}

	// Joining ".." from root should be rejected (escape attempt)
	if _, err := ws.Root().Join(".."); err == nil {
		t.Fatalf("expected error when joining '..' from root")
	}
}
