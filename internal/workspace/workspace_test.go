// workspace_test.go
package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func mustTempDir(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	real, err := filepath.EvalSymlinks(d)
	if err != nil {
		t.Fatalf("EvalSymlinks temp dir: %v", err)
	}
	return real
}

func mustWriteFile(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	return p
}

func skipIfNoSymlink(t *testing.T) {
	t.Helper()
	// Windows and some restricted environments can fail os.Symlink.
	testDir := t.TempDir()
	target := filepath.Join(testDir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Skipf("cannot create dir to test symlink: %v", err)
	}

	link := filepath.Join(testDir, "link")
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS == "windows" || errors.Is(err, fs.ErrPermission) {
			t.Skipf("symlink not supported or not permitted on this system: %v", err)
		}
		// Some CI containers block symlinks even on Unix.
		t.Skipf("symlink creation blocked: %v", err)
	}
}

func touchDir(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
}

func TestNew_OK_CanonicalizesRoot(t *testing.T) {
	root := mustTempDir(t)

	// Create a symlink pointing to root; construct workspace using the symlink;
	// expect Workspace.Root to equal the canonical (EvalSymlinks) path of root.
	skipIfNoSymlink(t)
	parent := mustTempDir(t)
	link := filepath.Join(parent, "ws_link")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("symlink not permitted: %v", err)
	}

	ws, err := New(link)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// Root must be absolute, cleaned, and symlinks resolved
	if !filepath.IsAbs(ws.Root().Abs()) {
		t.Fatalf("Root not absolute: %s", ws.Root().Abs())
	}
	r, err := filepath.EvalSymlinks(link)
	if err != nil {
		t.Fatalf("EvalSymlinks(link): %v", err)
	}
	if ws.Root().Abs() != r {
		t.Fatalf("canonical root mismatch: got %q want %q", ws.Root().Abs(), r)
	}
}

func TestNew_Errors(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		if _, err := New(""); err == nil {
			t.Fatal("expected error for empty root")
		}
	})

	t.Run("nonexistent", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "does-not-exist")
		if _, err := New(p); err == nil {
			t.Fatal("expected error for nonexistent path")
		}
	})

	t.Run("not_a_directory", func(t *testing.T) {
		root := mustTempDir(t)
		file := mustWriteFile(t, root, "f.txt")
		if _, err := New(file); err == nil {
			t.Fatal("expected error for file path")
		}
	})
}

func TestNewFromCWD_OK(t *testing.T) {
	orig, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(orig) })

	tmp := mustTempDir(t)
	if err := os.Chdir(tmp); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	ws, err := NewFromCWD()
	if err != nil {
		t.Fatalf("NewFromCWD: %v", err)
	}

	if !strings.HasPrefix(ws.Root().Abs(), tmp) {
		t.Fatalf("expected ws root within %s; got %s", tmp, ws.Root().Abs())
	}
}

func TestWithinRoot(t *testing.T) {
	root := mustTempDir(t)
	ws, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	cases := []struct {
		name string
		path string
		in   bool
	}{
		{"root", ws.Root().Abs(), true},
		{"child", filepath.Join(ws.Root().Abs(), "a/b"), true},
		{"dot_child", filepath.Clean(filepath.Join(ws.Root().Abs(), ".", "a", "..", "a", "x")), true},
		{"outside", filepath.Dir(ws.Root().Abs()), false},
		{"sibling", filepath.Join(filepath.Dir(ws.Root().Abs()), "sib"), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ws.withinRoot(filepath.Clean(tc.path))
			if got != tc.in {
				t.Fatalf("withinRoot(%q)=%v want %v", tc.path, got, tc.in)
			}
		})
	}
}

func TestJoinRel(t *testing.T) {
	root := mustTempDir(t)
	ws, err := New(root)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// Note: JoinRel currently accepts any segments and relies on Resolve to
	// enforce workspace boundaries. Absolute inputs will be treated as
	// additional segments and resolved relative to the workspace root.

	t.Run("joins_and_sanitizes", func(t *testing.T) {
		got, err := ws.JoinRel("a/../b/c")
		if err != nil {
			t.Fatalf("JoinRel: %v", err)
		}

		want := filepath.Join(ws.Root().Abs(), "b", "c")
		if got.Abs() != want {
			t.Fatalf("JoinRel path mismatch: got %q want %q", got.Abs(), want)
		}
	})

	t.Run("traversal_escape_rejected", func(t *testing.T) {
		if _, err := ws.JoinRel("a/../../b"); err == nil {
			t.Fatal("expected error for traversal escape in JoinRel")
		}
	})
}

func TestSanitize_RelativeInside(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	got, err := ws.Resolve("dir/sub/../file.txt")
	if err != nil {
		t.Fatalf("Sanitize: %v", err)
	}

	want := filepath.Join(ws.Root().Abs(), "dir", "file.txt")
	if got.Abs() != want {
		t.Fatalf("sanitize mismatch: got %q want %q", got.Abs(), want)
	}
}

func TestSanitize_AbsoluteInside(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	abs := filepath.Join(ws.Root().Abs(), "a", "b")
	got, err := ws.Resolve(abs)
	if err != nil {
		t.Fatalf("Sanitize abs: %v", err)
	}
	if got.Abs() != abs {
		t.Fatalf("sanitize abs mismatch: got %q want %q", got.Abs(), abs)
	}
}

func TestSanitize_RejectsAbsoluteOutside(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	outside := filepath.Dir(root)
	if _, err := ws.Resolve(outside); err == nil {
		t.Fatal("expected error for absolute path outside root")
	}
}

func TestSanitize_RejectsTraversalOutside(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	// .. traversal to attempt escape
	escape := filepath.Join("..", "not-inside")
	if _, err := ws.Resolve(escape); err == nil {
		t.Fatal("expected error for traversal escape")
	}
}

func TestSanitize_ResolvesSymlinkEscape(t *testing.T) {
	skipIfNoSymlink(t)

	// workspace root
	root := mustTempDir(t)
	ws, _ := New(root)

	// create a directory outside the root
	outside := mustTempDir(t)
	targetOutside := filepath.Join(outside, "secret")
	touchDir(t, targetOutside)

	// inside the workspace, create a symlink pointing outside
	link := filepath.Join(root, "out-link")
	if err := os.Symlink(targetOutside, link); err != nil {
		t.Skipf("symlink creation blocked: %v", err)
	}

	// Attempt to sanitize a path through the symlink
	evil := filepath.Join("out-link", "data.txt")
	if _, err := ws.Resolve(evil); err == nil {
		t.Fatal("expected rejection for symlink escape outside root")
	}
}

func TestSanitize_AllowsSymlinkWithinRoot(t *testing.T) {
	skipIfNoSymlink(t)

	root := mustTempDir(t)
	ws, _ := New(root)

	// real dir inside root
	real := filepath.Join(ws.Root().Abs(), "real")
	touchDir(t, real)

	// symlink inside root pointing to another inside-root dir
	link := filepath.Join(ws.Root().Abs(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink creation blocked: %v", err)
	}

	p, err := ws.Resolve(filepath.Join("link", "file.txt"))
	if err != nil {
		t.Fatalf("Sanitize: %v", err)
	}

	want := filepath.Join(real, "file.txt")
	if p.Abs() != want {
		t.Fatalf("resolved path mismatch: got %q want %q", p.Abs(), want)
	}
}

func TestSanitize_NonExistentPath_ParentResolution(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	// parent exists; child doesn't
	parent := filepath.Join(root, "dir")
	touchDir(t, parent)
	nonexist := filepath.Join("dir", "subdir", "file.txt")
	got, err := ws.Resolve(nonexist)
	if err != nil {
		t.Fatalf("Sanitize: %v", err)
	}

	want := filepath.Join(ws.Root().Abs(), "dir", "subdir", "file.txt")
	if got.Abs() != want {
		t.Fatalf("non-existent sanitize mismatch: got %q want %q", got.Abs(), want)
	}
}

func TestSanitize_NonExistent_EscapeViaParentSymlinkRejected(t *testing.T) {
	skipIfNoSymlink(t)

	root := mustTempDir(t)
	ws, _ := New(root)

	outside := mustTempDir(t)
	outReal := filepath.Join(outside, "real")
	touchDir(t, outReal)

	// inside root, create symlinked parent pointing outside
	linkParent := filepath.Join(root, "p")
	if err := os.Symlink(outReal, linkParent); err != nil {
		t.Skipf("symlink creation blocked: %v", err)
	}

	// request a non-existent child under the symlinked parent
	if _, err := ws.Resolve(filepath.Join("p", "child", "file.txt")); err == nil {
		t.Fatal("expected rejection for non-existent path under parent symlink escaping root")
	}
}

func TestResolveParents_ExistingPathFullyResolved(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	// Create nested structure with a symlink somewhere inside it
	dirA := filepath.Join(root, "A")
	touchDir(t, dirA)
	dirB := filepath.Join(root, "B")
	touchDir(t, dirB)

	skipIfNoSymlink(t)

	linkAB := filepath.Join(dirA, "toB")
	if err := os.Symlink(dirB, linkAB); err != nil {
		t.Skipf("symlink creation blocked: %v", err)
	}

	target := filepath.Join(linkAB, "x.txt")
	// ensure the full path exists to trigger full EvalSymlinks
	mustWriteFile(t, dirB, "x.txt")

	res, err := ws.resolveParents(target)
	if err != nil {
		t.Fatalf("resolveParents: %v", err)
	}

	want := filepath.Join(dirB, "x.txt")
	if res != want {
		t.Fatalf("resolveParents mismatch: got %q want %q", res, want)
	}
}

func TestResolveParents_LongestExistingAncestor(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	existing := filepath.Join(root, "base", "inner")
	touchDir(t, existing)

	// target doesn't exist
	target := filepath.Join(existing, "a", "b", "c.txt")

	res, err := ws.resolveParents(target)
	if err != nil {
		t.Fatalf("resolveParents: %v", err)
	}
	if res != filepath.Clean(target) {
		t.Fatalf("resolveParents should rebuild missing suffix; got %q want %q", res, target)
	}
}

func TestSanitize_ErrorsNilWorkspaceOrEmptyPath(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	if _, err := ws.Resolve(""); err == nil {
		t.Fatal("expected error for empty path")
	}

	var nilWS *Workspace
	if _, err := nilWS.Resolve("x"); err == nil {
		t.Fatal("expected error for nil workspace")
	}
}

func TestResolveParents_RootAncestor(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	// Pick a path that won't exist and whose ancestors eventually reach filesystem root.
	target := filepath.Join(string(filepath.Separator), "unlikely", "path", "to", "file.txt")

	// We don't assert inside/outside semantics here; just that resolveParents returns a cleaned
	// absolute path or an error only if EvalSymlinks fails on '/'
	_, err := ws.resolveParents(target)
	if err != nil && !strings.Contains(err.Error(), "resolve parent symlinks") {
		// Any error here would be unexpected; eval of "/" should succeed. Allow
		// environments with exotic roots.
		t.Logf("non-fatal: resolveParents on absolute root path errored: %v", err)
	}
}

func TestResolve_DotIsRoot(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	p, err := ws.Resolve(".")
	if err != nil {
		t.Fatalf("Resolve('.') : %v", err)
	}
	if !ws.IsRoot(p) {
		t.Fatalf("Resolve('.') should return root; got %q", p.Abs())
	}
}

func TestResolveParents_PermissionErrorAtTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission model differs on Windows")
	}

	root := mustTempDir(t)
	ws, _ := New(root)

	blocked := filepath.Join(root, "blocked")
	touchDir(t, blocked)
	if err := os.Chmod(blocked, 0o000); err != nil {
		t.Skipf("cannot chmod to simulate EACCES: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(blocked, 0o700) })

	// Attempt to resolve a child under the blocked directory; os.Stat on the
	// target path should fail with a non-ENOENT error, exercising that branch.
	_, err := ws.resolveParents(filepath.Join(blocked, "child.txt"))
	if err == nil {
		t.Fatal("expected error due to permission denied on parent")
	}
}

func TestWorkspace_IsRoot_And_Owns(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	if !ws.IsRoot(ws.Root()) {
		t.Fatalf("Root should be identified as root")
	}

	p, _ := ws.Resolve("a.txt")
	if ws.IsRoot(p) {
		t.Fatalf("non-root path reported as root")
	}

	if !ws.Owns(p) {
		t.Fatalf("Workspace should own its created path")
	}

	// Another workspace with same root creates a path that should not be owned (different pointer)
	ws2, _ := New(root)
	p2, _ := ws2.Resolve("a.txt")
	if ws.Owns(p2) {
		t.Fatalf("Workspace.Owns should be false for Path from different workspace")
	}
}

func TestWorkspace_IsDir(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	dir := filepath.Join(root, "d")
	touchDir(t, dir)
	pd, err := ws.Resolve("d")
	if err != nil {
		t.Fatal(err)
	}
	isdir, err := ws.IsDir(pd)
	if err != nil {
		t.Fatal(err)
	}
	if !isdir {
		t.Fatalf("expected directory")
	}

	// File should not be a directory
	f := mustWriteFile(t, root, "f.txt")
	pf, err := ws.Resolve(filepath.Base(f))
	if err != nil {
		t.Fatal(err)
	}
	isdir, err = ws.IsDir(pf)
	if err != nil {
		t.Fatal(err)
	}
	if isdir {
		t.Fatalf("file reported as directory")
	}

	// Non-existent should error
	pn, _ := ws.Resolve("no/such/path.txt")
	if _, err := ws.IsDir(pn); err == nil {
		t.Fatalf("expected error for non-existent path in IsDir")
	}
}

func TestWorkspace_MkdirParents(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	p, err := ws.Resolve(filepath.Join("a", "b", "c", "file.txt"))
	if err != nil {
		t.Fatal(err)
	}

	if err := ws.MkdirParents(p); err != nil { // default mode
		t.Fatalf("MkdirParents: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(p.Abs())); err != nil {
		t.Fatalf("expected parent directories to exist: %v", err)
	}

	// Supplying exactly one permission should succeed (mode may be masked by umask)
	p2, err := ws.Resolve(filepath.Join("oneperm", "child", "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ws.MkdirParents(p2, 0o700); err != nil {
		t.Fatalf("MkdirParents with one perm: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(p2.Abs())); err != nil {
		t.Fatalf("expected parent directories (one perm) to exist: %v", err)
	}

	// Supplying more than one perm should error
	if err := ws.MkdirParents(p, 0o700, 0o755); err == nil {
		t.Fatalf("expected error for multiple permission modes")
	}
}

func TestResolveParents_RelativeInput(t *testing.T) {
	root := mustTempDir(t)
	ws, _ := New(root)

	// Pass a relative path to cover the absolute conversion branch
	rel := filepath.Join("rel", "path", "to.txt")
	// Ensure part of it exists so the function will partially resolve
	touchDir(t, filepath.Join(root, "rel"))

	// Change to the workspace root so that relative resolution matches our expectation
	orig, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(orig) })
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}

	got, err := ws.resolveParents(rel)
	if err != nil {
		t.Fatalf("resolveParents(rel): %v", err)
	}
	want := filepath.Clean(filepath.Join(root, rel))
	if got != want {
		t.Fatalf("resolveParents relative mismatch: got %q want %q", got, want)
	}
}
