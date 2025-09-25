package git

import (
	"bufio"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	gitignore "github.com/go-git/go-git/v5/plumbing/format/gitignore"
)

// GitignorePatternStack holds an ordered set of patterns representing the
// effective .gitignore state at a given directory depth.
type GitignorePatternStack struct {
	patterns []gitignore.Pattern
}

func (s GitignorePatternStack) Append(ps []gitignore.Pattern) GitignorePatternStack {
	out := make([]gitignore.Pattern, len(s.patterns)+len(ps))
	copy(out, s.patterns)
	copy(out[len(s.patterns):], ps)
	return GitignorePatternStack{patterns: out}
}

func (s GitignorePatternStack) Match(relPath string, isDir bool) bool {
	if len(s.patterns) == 0 {
		return false
	}
	m := gitignore.NewMatcher(s.patterns)
	segments := splitPath(relPath)
	return m.Match(segments, isDir)
}

// GitIgnoreEngine loads and parses .gitignore files relative to a root
type GitIgnoreEngine struct {
	root string
}

func NewGitIgnoreEngine(root string) *GitIgnoreEngine {
	return &GitIgnoreEngine{root: root}
}

// ShouldIgnore is a convenience for non-recursive listings using only the
// root-level .gitignore (no per-directory stacking).
func (g *GitIgnoreEngine) ShouldIgnore(relPath string, isDir bool) bool {
	ps, _ := g.parseIgnoreFile(g.root) // root-level only
	stack := GitignorePatternStack{patterns: ps}

	if isDir && isVCSPath(relPath) {
		return true
	}
	return stack.Match(relPath, isDir)
}

// parseIgnoreFile reads ".gitignore" in dir and parses lines into Patterns.
// dir may be absolute or root-relative; baseDir used for anchored rules.
func (g *GitIgnoreEngine) parseIgnoreFile(dir string) ([]gitignore.Pattern, error) {
	absDir := dir
	if !filepath.IsAbs(absDir) {
		absDir = filepath.Join(g.root, dir)
	}
	file := filepath.Join(absDir, ".gitignore")
	fd, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer fd.Close()

	var patterns []gitignore.Pattern
	baseRel, _ := filepath.Rel(g.root, absDir)
	sc := bufio.NewScanner(fd)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		// Skip comments and blank lines
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p := gitignore.ParsePattern(line, splitPath(baseRel))
		patterns = append(patterns, p)
	}
	_ = sc.Err() // ignore scan error silently; treat as no patterns
	return patterns, nil
}

func isVCSPath(rel string) bool {
	for _, seg := range splitPath(rel) {
		switch seg {
		case ".git", ".hg", ".svn":
			return true
		}
	}
	return false
}

// walkGitignoreAware walks starting at startDir, stacking .gitignore rules per directory.
// visit is called for every entry; returning fs.SkipDir prunes descent; any other non-nil error stops the walk.
func WalkGitignoreAware(ctx context.Context, startDir, root string, engine *GitIgnoreEngine,
	visit func(path string, d fs.DirEntry, patterns GitignorePatternStack) error,
) error {
	// Internal recursive descent to maintain pattern stack
	var recur func(cur string, stack GitignorePatternStack) error

	recur = func(cur string, stack GitignorePatternStack) error {
		// Load .gitignore for this directory if present
		if ps, err := engine.parseIgnoreFile(cur); err == nil && len(ps) > 0 {
			stack = stack.Append(ps)
		}

		entries, err := os.ReadDir(cur)
		if err != nil {
			return err
		}

		for _, de := range entries {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			full := filepath.Join(cur, de.Name())
			rel, _ := filepath.Rel(root, full)
			isDir := de.IsDir()

			if isDir && isVCSPath(rel) {
				continue
			}

			// Decide prune before visiting children
			if stack.Match(rel, isDir) {
				if isDir {
					continue // prune ignored dir
				}
				// still call visitor? behavior: skip entirely
				continue
			}

			if err := visit(full, de, stack); err != nil {
				if err == fs.SkipDir {
					continue
				}
				return err
			}

			if isDir {
				if err := recur(full, stack); err != nil {
					if err == fs.SkipDir {
						continue
					}
					return err
				}
			}
		}
		return nil
	}

	// Call visit on the startDir itself to let caller skip printing root
	rootDE, err := os.Stat(startDir)
	if err != nil {
		return err
	}
	_ = rootDE // not printed
	return recur(startDir, GitignorePatternStack{})
}

func splitPath(p string) []string {
	if p == "" || p == "." {
		return nil
	}
	parts := strings.Split(filepath.ToSlash(p), "/")
	out := make([]string, 0, len(parts))
	for _, s := range parts {
		if s == "" {
			continue
		}
		out = append(out, s)
	}
	return out
}
