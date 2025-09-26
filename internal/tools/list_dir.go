package tools

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/git"
	"github.com/midsbie/monke/internal/workspace"
)

// TODO: make configurable
const maxEntries = 1000

var _ ToolProvider = (*ListDirTool)(nil)

// ListDirTool implements directory listing functionality
type ListDirTool struct{ WS *workspace.Workspace }

type listDirArgs struct {
	absPath   string
	recursive bool
}

// ToolInfo returns the schema information for the LIST_DIR tool
func (t *ListDirTool) ToolInfo() *schema.ToolInfo {
	return makeToolInfo("LIST_DIR", `
Enumerate directory contents (optionally recursive) inside workspace.

Use this tool when:
- exploring unknown codebase.
- need a quick map of files/dirs before searching or reading.

Avoid this tool when:
- already know exact paths
- need content or text search`,
		map[string]*schema.ParameterInfo{
			"path":      str("The directory to search in", true),
			"recursive": boolean("Recurse into subdirectories", false),
		},
		nil,
	)
}

func (t *ListDirTool) IsInternal() bool  { return false }
func (t *ListDirTool) HumanName() string { return "List directory" }

func (t *ListDirTool) Preview(ctx context.Context, args *Args) (string, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return "", err
	}

	flags := "-la"
	if va.recursive {
		flags += "R"
	}
	return fmt.Sprintf("ls %s %s", flags, va.absPath), nil
}

func (t *ListDirTool) Run(ctx context.Context, args *Args) *ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return &ToolResult{Error: err}
	}

	root := t.WS.Root
	engine := git.NewGitIgnoreEngine(root)

	var b strings.Builder
	written := 0
	trunc := false

	writeLine := func(info fs.FileInfo, name string) {
		if written >= maxEntries {
			if !trunc {
				b.WriteString(fmt.Sprintf("... (output truncated to %d entries)\n", maxEntries))
				trunc = true
			}
			return
		}
		perms := permString(info.Mode())
		size := info.Size()
		b.WriteString(fmt.Sprintf("%s %d %s\n", perms, size, name))
		written++
	}

	if !va.recursive {
		entries, err := os.ReadDir(va.absPath)
		if err != nil {
			return &ToolResult{Error: fmt.Errorf("failed to read directory: %w", err)}
		}
		for _, de := range entries {
			select {
			case <-ctx.Done():
				return &ToolResult{Error: ctx.Err()}
			default:
			}
			full := filepath.Join(va.absPath, de.Name())
			rel, _ := filepath.Rel(root, full)
			isDir := de.IsDir()
			if engine.ShouldIgnore(rel, isDir) {
				continue
			}
			info, err := de.Info()
			if err != nil {
				// best-effort: skip unreadable entries
				continue
			}
			writeLine(info, de.Name())
			if trunc {
				break
			}
		}
	} else {
		// Recursive walk with per-directory .gitignore accumulation
		err := git.WalkGitignoreAware(ctx, va.absPath, root, engine, func(
			path string, d fs.DirEntry, patterns git.GitignorePatternStack) error {
			if path == va.absPath {
				return nil
			}

			rel, _ := filepath.Rel(root, path)
			isDir := d.IsDir()
			if patterns.Match(rel, isDir) {
				if isDir {
					return fs.SkipDir // prune ignored directories
				}
				return nil // skip files
			}

			info, err := d.Info()
			if err != nil {
				return nil
			}

			name := strings.TrimPrefix(path, va.absPath+string(os.PathSeparator))
			writeLine(info, name)
			if trunc {
				return fmt.Errorf("truncate")
			}
			return nil
		})
		if err != nil && err.Error() != "truncate" {
			return &ToolResult{Error: fmt.Errorf("failed to walk directory: %w", err)}
		}
	}

	return &ToolResult{
		Content:       strings.TrimRight(b.String(), "\n"),
		IsTerminating: false,
	}
}

func (t *ListDirTool) validateAndNormalizeArgs(args *Args) (*listDirArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	path, err := args.RequiredString("path")
	if err != nil {
		return nil, err
	}

	recursive := args.Bool("recursive", false)

	absPath, err := t.WS.Sanitize(path)
	if err != nil {
		return nil, fmt.Errorf("invalid path: %w", err)
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("cannot access path: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("path is not a directory: %s", path)
	}

	return &listDirArgs{
		absPath:   absPath,
		recursive: recursive,
	}, nil
}

func permString(m os.FileMode) string {
	var b [10]byte
	// file type
	switch {
	case m.IsDir():
		b[0] = 'd'
	case m&os.ModeSymlink != 0:
		b[0] = 'l'
	case m&os.ModeSocket != 0:
		b[0] = 's'
	case m&os.ModeNamedPipe != 0:
		b[0] = 'p'
	case m&os.ModeDevice != 0:
		b[0] = 'b' // block/char devices—collapsed
	default:
		b[0] = '-'
	}
	// rwx for user/group/other
	perms := []struct {
		r, w, x os.FileMode
	}{
		{0400, 0200, 0100},
		{0040, 0020, 0010},
		{0004, 0002, 0001},
	}
	i := 1
	for _, p := range perms {
		if m&p.r != 0 {
			b[i] = 'r'
		} else {
			b[i] = '-'
		}
		i++
		if m&p.w != 0 {
			b[i] = 'w'
		} else {
			b[i] = '-'
		}
		i++
		if m&p.x != 0 {
			b[i] = 'x'
		} else {
			b[i] = '-'
		}
		i++
	}
	return string(b[:])
}
