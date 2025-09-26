package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Workspace represents the sandboxed root directory for all filesystem operations.
// All paths used by tools must resolve within this root after cleaning and symlink resolution.
type Workspace struct {
	// Root is the canonical absolute path (cleaned and with symlinks resolved) to the workspace root.
	Root string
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

	return &Workspace{Root: realAbs}, nil
}

// NewFromCWD creates a Workspace using the current working directory as root.
func NewFromCWD() (*Workspace, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("failed to get current working directory: %w", err)
	}
	return New(cwd)
}

// Sanitize ensures that the provided path is within the workspace root after
// cleaning and resolving symlinks in existing parent directories.
// It returns the sanitized absolute path.
//
// Behavior:
// - Relative paths are interpreted relative to the workspace root.
// - Absolute paths must already be within the workspace root; otherwise rejected.
// - For non-existent targets, parent directories are evaluated to avoid symlink escapes.
func (w *Workspace) Sanitize(path string) (string, error) {
	if w == nil {
		return "", errors.New("workspace is nil")
	}
	if path == "" {
		return "", errors.New("path cannot be empty")
	}

	var abs string
	if filepath.IsAbs(path) {
		abs = filepath.Clean(path)
	} else {
		abs = filepath.Join(w.Root, path)
		abs = filepath.Clean(abs)
	}

	// Resolve symlinks along the existing parent chain and verify inside root
	real, err := w.resolveParents(abs)
	if err != nil {
		return "", err
	}

	if !w.withinRoot(real) {
		return "", fmt.Errorf("path escapes workspace root: %s", path)
	}

	return real, nil
}

// JoinRel joins a workspace-relative path to the root and returns a sanitized absolute path.
func (w *Workspace) JoinRel(rel string) (string, error) {
	if filepath.IsAbs(rel) {
		// For strictness, disallow absolute inputs here; use Sanitize if absolute paths
		// need to be checked.
		return "", fmt.Errorf("expected workspace-relative path, got absolute: %s", rel)
	}
	return w.Sanitize(rel)
}

// withinRoot checks if the given absolute path is inside the workspace root.
func (w *Workspace) withinRoot(abs string) bool {
	abs = filepath.Clean(abs)
	root := filepath.Clean(w.Root)

	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return false
	}

	// Inside root if rel is "." or does not start with "..".
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && rel != "..")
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
		return resolved, nil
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
