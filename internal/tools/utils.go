package tools

import (
	"fmt"
	"strings"

	"github.com/midsbie/monke/internal/workspace"
)

func escapePath(s string) string {
	// wrap in single quotes and escape embedded single quotes POSIX-style: ' -> '\''
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func truncateForPreview(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func resolveFile(w *workspace.Workspace, file string) (workspace.Path, error) {
	p, err := w.Resolve(file)
	if err != nil {
		return workspace.Path{}, fmt.Errorf("invalid path (%s): %w", file, err)
	} else if err := verifyPathIsFile(w, p); err != nil {
		return workspace.Path{}, err
	}

	return p, nil
}

func verifyPathIsFile(w *workspace.Workspace, p workspace.Path) error {
	if ok, err := w.IsDir(p); err != nil {
		return fmt.Errorf("cannot access path (%s): %w", p.Rel(), err)
	} else if ok {
		return fmt.Errorf("path is a directory: %s", p.Rel())
	}

	return nil
}

func resolveDir(w *workspace.Workspace, dir string) (workspace.Path, error) {
	p, err := w.Resolve(dir)
	if err != nil {
		return workspace.Path{}, fmt.Errorf("invalid path (%s): %w", dir, err)
	} else if err := verifyPathIsDir(w, p); err != nil {
		return workspace.Path{}, err
	}

	return p, nil
}

func verifyPathIsDir(w *workspace.Workspace, p workspace.Path) error {
	if ok, err := w.IsDir(p); err != nil {
		return fmt.Errorf("cannot access path (%s): %w", p.Rel(), err)
	} else if !ok {
		return fmt.Errorf("path is not a directory: %s", p.Rel())
	}

	return nil
}
