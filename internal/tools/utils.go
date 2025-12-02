package tools

import (
	"fmt"
	"os"
	"strings"

	"github.com/martinohmann/go-difflib/difflib"
	"github.com/midsbie/monke/internal/workspace"
)

const defaultMaxPreview = 120

func preview(s string, max ...int) string {
	size := func() int {
		if len(max) > 0 {
			return max[0]
		}
		return defaultMaxPreview
	}()

	if len(s) > size {
		return s[:size] + "…"
	}

	return s
}

func escapePath(s string) string {
	// wrap in single quotes and escape embedded single quotes POSIX-style: ' -> '\''
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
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

func computeDiff(p workspace.Path, a, b string) (string, error) {
	r := p.Rel()
	diff := difflib.UnifiedDiff{
		A:        difflib.SplitLines(a),
		B:        difflib.SplitLines(b),
		FromFile: r,
		ToFile:   r,
		Context:  3,
	}
	text, err := difflib.GetUnifiedDiffString(diff)
	if err != nil {
		return "", fmt.Errorf("failed to compute diff: %w", err)
	}

	return text, nil
}

func readFileText(p workspace.Path) (string, bool, error) {
	data, err := os.ReadFile(p.Abs())
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, err
	}

	return normalizeLF(string(data)), true, nil
}

func normalizeLF(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}
