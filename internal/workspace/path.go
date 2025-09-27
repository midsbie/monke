package workspace

import (
	"path/filepath"
)

type Path struct {
	w   *Workspace
	abs string // canonical absolute path inside w.Root
}

// Abs returns the canonical absolute path.
func (p Path) Abs() string { return p.abs }

// Rel returns the workspace-relative form for display/logging.
func (p Path) Rel() string {
	rel, err := filepath.Rel(p.w.Root().abs, p.abs)
	if err != nil {
		// invariant: should not happen once constructed via Resolve
		return p.abs
	}
	return filepath.Clean(rel)
}

// Equal compares two paths for identity (same workspace and same absolute path).
func (p Path) Equal(other Path) bool { return p.w == other.w && p.abs == other.abs }

// Join returns a new Path by appending elements to this path, re-resolving policy.
func (p Path) Join(elem ...string) (Path, error) {
	if len(elem) == 0 {
		return p, nil
	}
	return p.w.Resolve(filepath.Join(append([]string{p.abs}, elem...)...))
}

// String prints the relative path for ergonomics.
func (p Path) String() string { return p.Rel() }
