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
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/workspace"
)

// TODO: make configurable
const maxEntries = 1000

var _ Provider = (*ListDirTool)(nil)

// ListDirTool implements directory listing functionality
type ListDirTool struct {
	WS       *workspace.Workspace
	toolInfo *schema.ToolInfo
}

type listDirArgs struct {
	workdir   workspace.Path
	recursive bool
}

// NewListDirTool creates a new ListDirTool with cached schema
func NewListDirTool(ws *workspace.Workspace) *ListDirTool {
	return &ListDirTool{
		WS: ws,
		toolInfo: makeToolInfo("LIST_DIR", fmt.Sprintf(`
Enumerate directory contents (optionally recursive) inside the current workspace.

Behavior:
- Lists files and directories with POSIX-style permissions and byte sizes.
- Honors repository .gitignore rules, skipping ignored entries.
- Supports optional recursion into subdirectories under the given path.
- Limits output to the first %d entries and appends a truncation note if exceeded.

Use When:
- Getting oriented in an unfamiliar part of the workspace.
- Needing a quick map of files/directories before using FIND_FILES, GREP_REPO, or READ_FILE.

Avoid When:
- You already know the exact file path and want to read or edit it directly (use READ_FILE or EDIT_FILE instead).
- You need content or text search across files (use GREP_REPO instead).`, maxEntries),
			map[string]*schema.ParameterInfo{
				"path":      str("Workspace-relative directory to list; omit or use \".\" to list from the workspace root.", false),
				"recursive": boolean("If true, recursively list entries under 'path'; if false (default), list only the immediate contents.", false),
			},
			nil,
		),
	}
}

func (t *ListDirTool) ToolInfo() *schema.ToolInfo { return t.toolInfo }
func (t *ListDirTool) Name() string               { return t.toolInfo.Name }
func (t *ListDirTool) HumanName() string          { return "List directory" }
func (t *ListDirTool) IsInternal() bool           { return false }
func (t *ListDirTool) IsSafe() bool               { return true }

func (t *ListDirTool) Describe(args *Args) (*ToolDescription, error) {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return nil, err
	}

	rel := va.workdir.Rel()
	if rel == "" {
		rel = "."
	}
	title := fmt.Sprintf("List directory %s", rel)

	pt := t.buildPreview(va)

	locs := []types.ToolLocation{
		{Path: rel},
	}

	return &ToolDescription{
		Title:     title,
		Kind:      types.ToolKindSearch,
		Preview:   pt,
		Locations: locs,
	}, nil
}

func (t *ListDirTool) buildPreview(va *listDirArgs) string {
	flags := "-la"
	if va.recursive {
		flags += "R"
	}
	return fmt.Sprintf("ls %s %s", flags, va.workdir.Rel())
}

func (t *ListDirTool) Run(ctx context.Context, args *Args) ToolResult {
	va, err := t.validateAndNormalizeArgs(args)
	if err != nil {
		return ToolFailure{Err: err}
	}

	root := t.WS.Root().Abs()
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

	wd := va.workdir.Abs()
	if !va.recursive {
		entries, err := os.ReadDir(wd)
		if err != nil {
			return ToolFailure{Err: fmt.Errorf("failed to read directory: %w", err)}
		}

		for _, de := range entries {
			select {
			case <-ctx.Done():
				return ToolFailure{Err: ctx.Err()}
			default:
			}

			full := filepath.Join(wd, de.Name())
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
		err := git.WalkGitignoreAware(ctx, wd, root, engine, func(
			path string, d fs.DirEntry, patterns git.GitignorePatternStack) error {
			if path == wd {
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

			name := strings.TrimPrefix(path, wd+string(os.PathSeparator))
			writeLine(info, name)
			if trunc {
				return fmt.Errorf("truncate")
			}

			return nil
		})

		if err != nil && err.Error() != "truncate" {
			return ToolFailure{Err: fmt.Errorf("failed to walk directory: %w", err)}
		}
	}

	summary := fmt.Sprintf("Listed %d entries", written)
	if trunc {
		summary = fmt.Sprintf("Listed %d entries (truncated)", maxEntries)
	}

	return ToolSuccess{
		Content:       strings.TrimRight(b.String(), "\n"),
		IsTerminating: false,
		Summary:       summary,
		Metrics:       map[string]int{"entries": written},
		DisplayMode:   types.ToolDisplaySummaryOnly,
	}
}

func (t *ListDirTool) validateAndNormalizeArgs(args *Args) (*listDirArgs, error) {
	if t.WS == nil {
		return nil, fmt.Errorf("workspace not configured")
	}

	path := args.String("path", ".")
	recursive := args.Bool("recursive", false)

	workdir, err := resolveDir(t.WS, path)
	if err != nil {
		return nil, fmt.Errorf("invalid path: %w", err)
	}

	return &listDirArgs{
		workdir:   workdir,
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
