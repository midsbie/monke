package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrEmptyPath    = errors.New("path cannot be empty")
	ErrOutsideRoot  = errors.New("path escapes workspace root")
	ErrNilWorkspace = errors.New("workspace is nil")
)

// Workspace represents the sandboxed root directory for all filesystem operations.
// All paths used by tools must resolve within this root after cleaning and symlink resolution.
type Workspace struct {
	// root is the canonical absolute path (cleaned and with symlinks resolved) to the workspace root.
	root string
}

// New creates a Workspace rooted at the provided path. The path is made absolute,
// cleaned, and symlinks are resolved. Returns error if the path does not exist or is not a directory.
func New(root string) (*Workspace, error) {
	if root == "" {
		return nil, errors.New("workspace root cannot be empty")
	}

	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("invalid workspace root: %w", err)
	}

	// Ensure it exists and is a directory
	if info, err := os.Stat(abs); err != nil {
		return nil, fmt.Errorf("cannot access workspace root: %w", err)
	} else if !info.IsDir() {
		return nil, fmt.Errorf("workspace root is not a directory: %s", abs)
	}

	// Resolve symlinks in the root itself for canonicalization
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve workspace root symlinks: %w", err)
	}

	// Clean and ensure absolute
	realAbs, err := filepath.Abs(filepath.Clean(real))
	if err != nil {
		return nil, fmt.Errorf("failed to canonicalize workspace root: %w", err)
	}

	return &Workspace{root: realAbs}, nil
}

// NewFromCWD creates a Workspace using the current working directory as root.
func NewFromCWD() (*Workspace, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("failed to get current working directory: %w", err)
	}
	return New(cwd)
}

// Root returns the absolute canonical path to the workspace root.
func (w *Workspace) Root() Path {
	return Path{w: w, abs: w.root}
}

// IsRoot reports whether the given Path is the workspace root.
func (w *Workspace) IsRoot(p Path) bool {
	return w.root == p.abs
}

// Resolve takes arbitrary input (abs or rel), canonicalizes, validates inside root, and returns a
// Path.
func (w *Workspace) Resolve(in string) (Path, error) {
	if w == nil {
		return Path{}, ErrNilWorkspace
	}

	// Should we accept empty input as root? As it stands, this is forcing clients to pass in
	// "." for root.
	if in == "" {
		return Path{}, ErrEmptyPath
	}

	var abs string
	if filepath.IsAbs(in) {
		abs = filepath.Clean(in)
	} else {
		abs = filepath.Clean(filepath.Join(w.root, in))
	}

	real, err := w.resolveParents(abs)
	if err != nil {
		return Path{}, err
	}

	if !w.withinRoot(real) {
		return Path{}, fmt.Errorf("%w: %s", ErrOutsideRoot, in)
	}
	return Path{w: w, abs: filepath.Clean(real)}, nil
}

// Owns reports whether the path originated from this workspace.
func (w *Workspace) Owns(p Path) bool { return p.w == w } // Maybe add: || p.w.root == w.root

// JoinRel joins relative segments to the workspace root.
func (w *Workspace) JoinRel(elem ...string) (Path, error) {
	return w.Resolve(filepath.Join(append([]string{w.root}, elem...)...))
}

// IsDir reports whether the WSPath points to an existing directory.
func (w *Workspace) IsDir(p Path) (bool, error) {
	info, err := os.Stat(p.abs)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

// MkdirParents creates all parent directories for the WSPath.
func (w *Workspace) MkdirParents(p Path, perms ...os.FileMode) error {
	if len(perms) > 1 {
		return fmt.Errorf("only one permission mode can be provided")
	}

	dir := filepath.Dir(p.Abs())
	return os.MkdirAll(dir, (func() os.FileMode {
		if len(perms) == 1 {
			return perms[0]
		}
		return os.FileMode(0755)
	})())
}

// withinRoot checks if the given absolute path is inside the workspace root.
func (w *Workspace) withinRoot(abs string) bool {
	rel, err := filepath.Rel(w.root, filepath.Clean(abs))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)))
}

// resolveParents resolves symlinks for the longest existing prefix.
// If the full path exists, it is fully resolved; otherwise it resolves
// as far as possible and appends the remaining suffix segments.
func (w *Workspace) resolveParents(p string) (string, error) {
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) {
		var err error
		p, err = filepath.Abs(p)
		if err != nil {
			return "", err
		}
	}

	// Resolve completely if full path exists.
	if _, err := os.Stat(p); err == nil {
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil {
			return "", fmt.Errorf("resolve symlinks: %w", err)
		}
		return filepath.Clean(resolved), nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}

	// Walk up to the longest existing ancestor.
	cur := filepath.Dir(p)
	rest := []string{filepath.Base(p)}
	for {
		if _, err := os.Stat(cur); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}

		parent := filepath.Dir(cur)
		if parent == cur { // reached filesystem root
			break
		}

		rest = append(rest, filepath.Base(cur))
		cur = parent
	}

	// Resolve symlinks on the existing prefix.
	baseResolved, err := filepath.EvalSymlinks(cur)
	if err != nil {
		return "", fmt.Errorf("resolve parent symlinks: %w", err)
	}

	// Rebuild by appending missing segments.
	for i := len(rest) - 1; i >= 0; i-- {
		baseResolved = filepath.Join(baseResolved, rest[i])
	}
	return filepath.Clean(baseResolved), nil
}
