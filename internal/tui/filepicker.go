package tui

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	"log/slog"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/matcher"
	"github.com/midsbie/monke/internal/workspace"
)

type CancelFilePickerMsg struct{}

type SubmitFilePickerMsg struct {
	Selection string
}

// FilePicker encapsulates workspace-scoped file indexing, filtering and selection.
// It renders a simple vertical list of up to N matches and exposes navigation APIs.
type FilePicker struct {
	MaxItems int

	ws   *workspace.Workspace
	root string // absolute root path

	active bool
	query  string

	// full index of workspace-relative paths using forward slashes
	index []string

	// filtered view (subset of index)
	filtered []string

	// list UI for selection and rendering
	ml *MenuList
}

// NewFilePicker constructs a picker. If ws is nil, it uses the current working directory.
func NewFilePicker(ws *workspace.Workspace) *FilePicker {
	return &FilePicker{
		MaxItems: 10,
		ws:       ws,
	}
}

func (fp *FilePicker) Init() tea.Cmd {
	return nil
}

func (fp *FilePicker) Update(msg tea.Msg) (*FilePicker, tea.Cmd) {
	if !fp.Active() {
		return fp, nil
	}

	switch t := msg.(type) {
	case tea.KeyMsg:
		switch t.String() {
		case "up", "down", "pgup", "pgdown", "home", "end":
			fp.updateNavKey(t)
			return fp, nil
		}

		switch {
		case key.Matches(t, globalKeyMap.Cancel):
			return fp, Dispatch(CancelFilePickerMsg{})

		case key.Matches(t, globalKeyMap.Submit):
			sel, ok := fp.SelectedPath()
			if !ok {
				sel = fp.query
			}
			return fp, Dispatch(SubmitFilePickerMsg{
				Selection: sel,
			})
		}
	}

	return fp, nil
}

// View renders up to max items in a vertical list. Returns empty string when inactive or no items.
func (fp *FilePicker) View() string {
	if !fp.active || fp.ml == nil || len(fp.ml.items) == 0 {
		return ""
	}

	// MenuList already keeps only visible items; just render it.
	return fp.ml.View()
}

func (fp *FilePicker) ShouldHandleKey(msg tea.KeyMsg) bool {
	if !fp.active {
		return false
	}

	switch msg.String() {
	case "up", "down", "pgup", "pgdown", "home", "end":
		return true
	}

	switch {
	case key.Matches(msg, globalKeyMap.Cancel), key.Matches(msg, globalKeyMap.Submit):
		return true
	}

	return false
}

// Active reports whether the picker is currently active.
func (fp *FilePicker) Active() bool { return fp.active }

// Activate starts the picker and ensures the index is built lazily.
func (fp *FilePicker) Activate() tea.Cmd {
	if fp.active {
		return nil
	}

	fp.ensureWorkspace()
	fp.ensureIndex()
	fp.active = true

	hints := []Hint{
		{Keys: []string{"up", "down"}, Desc: "select"},
		{Key: globalKeyMap.Submit.Help().Key, Desc: "insert"},
		{Key: globalKeyMap.Cancel.Help().Key, Desc: "cancel"},
		{Key: globalKeyMap.Quit.Help().Key, Desc: "quit"},
	}
	return Dispatch(PushHintBarMsg{Hints: hints})
}

// Deactivate stops the picker and clears transient UI state. The index is kept cached.
func (fp *FilePicker) Deactivate() tea.Cmd {
	fp.active = false
	fp.query = ""
	fp.filtered = nil
	fp.ml = nil
	return Dispatch(PopHintBarMsg{})
}

// SetQuery updates the filter query and refreshes the visible list.
func (fp *FilePicker) SetQuery(q string) {
	fp.query = q
	fp.applyFilter()
}

// HasMatches reports whether the current filter yielded any candidates.
func (fp *FilePicker) HasMatches() bool { return len(fp.filtered) > 0 }

// SelectedPath returns the currently selected file as a workspace-relative path.
func (fp *FilePicker) SelectedPath() (string, bool) {
	if !fp.active || fp.ml == nil || len(fp.ml.items) == 0 {
		return "", false
	}

	return fp.ml.items[fp.ml.selected].Label, true
}

func (fp *FilePicker) SetWorkspace(ws *workspace.Workspace) {
	fp.ws = ws
	fp.root = ""
	fp.index = nil
	fp.filtered = nil
	if fp.ml != nil {
		fp.ml.items = nil
		fp.ml.selected = 0
	}

	if fp.active {
		fp.ensureWorkspace()
		fp.ensureIndex()
		fp.applyFilter()
	}
}

// updateNavKey handles navigation keys. It returns true if the key was handled.
func (fp *FilePicker) updateNavKey(k tea.KeyMsg) bool {
	if !fp.active || fp.ml == nil || len(fp.ml.items) == 0 {
		return false
	}

	switch k.String() {
	case "up":
		lv := len(fp.ml.items)
		fp.ml.selected = (fp.ml.selected - 1 + lv) % lv
		return true
	case "down":
		lv := len(fp.ml.items)
		fp.ml.selected = (fp.ml.selected + 1) % lv
		return true
	case "pgup":
		step := min(10, len(fp.ml.items))
		fp.ml.selected = max(fp.ml.selected-step, 0)
		return true
	case "pgdown":
		step := min(10, len(fp.ml.items))
		maxIdx := len(fp.ml.items) - 1
		fp.ml.selected = min(fp.ml.selected+step, maxIdx)
		return true
	case "home":
		fp.ml.selected = 0
		return true
	case "end":
		fp.ml.selected = len(fp.ml.items) - 1
		return true
	default:
		return false
	}
}

func (fp *FilePicker) ensureWorkspace() {
	if fp.ws != nil && fp.root != "" {
		return
	}
	if fp.ws == nil {
		ws, err := workspace.NewFromCWD()
		if err != nil {
			slog.Error("filepicker: failed to init workspace", "err", err)
			return
		}
		fp.ws = ws
	}
	fp.root = fp.ws.Root().Abs()
}

func (fp *FilePicker) ensureIndex() {
	if fp.root == "" || len(fp.index) > 0 {
		return
	}
	// Ignore common heavy/irrelevant directories
	ignore := map[string]struct{}{
		".git": {}, "node_modules": {}, "dist": {}, "build": {}, "target": {},
		"bin": {}, "obj": {}, ".cache": {}, ".gocache": {}, ".gocache-local": {},
	}
	root := fp.root
	var rels []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if _, skip := ignore[d.Name()]; skip {
				return fs.SkipDir
			}
			// Include directory in index (with "/" suffix)
			if path != root {
				rel, err := filepath.Rel(root, path)
				if err == nil {
					rels = append(rels, filepath.ToSlash(rel)+"/")
				}
			}
			return nil
		}
		if !strings.HasPrefix(path, root) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err == nil {
			rels = append(rels, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(rels)
	fp.index = rels
}

func (fp *FilePicker) applyFilter() {
	fp.filtered = filter(fp.query, fp.index, fp.MaxItems)
	visible := fp.filtered
	if len(visible) > fp.MaxItems {
		visible = visible[:fp.MaxItems]
	}

	items := make([]MenuItem, 0, len(visible))
	for i, p := range visible {
		items = append(items, MenuItem{ID: i, Label: p})
	}

	if fp.ml == nil {
		fp.ml = NewMenuList(items, 0)
		fp.ml.Vertical = true
		return
	}

	fp.ml.items = items
	if fp.ml.selected >= len(items) {
		if len(items) > 0 {
			fp.ml.selected = len(items) - 1
		} else {
			fp.ml.selected = 0
		}
	}
}

func filter(query string, items []string, maxc int) []string {
	if query == "" {
		limit := min(maxc, len(items))
		return append([]string(nil), items[:limit]...)
	}

	if strings.Contains(query, "/") {
		tokens := matcher.TokenizeSlashQuery(query)
		wantsDir := strings.HasSuffix(query, "/")

		type cand struct {
			path  string
			score int
		}

		cands := make([]cand, 0, maxc)
		sm := matcher.SegmentPrefixMatcher{}
		for _, p := range items {
			// Strip trailing slash for matching so directories can match last segment
			matchPath := strings.TrimSuffix(p, "/")
			if score, ok := sm.Match(matchPath, tokens); ok {
				// Boost score if query tokens match in basename
				basename := filepath.Base(matchPath)
				for _, tok := range tokens {
					if strings.Contains(strings.ToLower(basename), strings.ToLower(tok)) {
						score += 10
						break
					}
				}
				// Boost score for directories when query ends with "/"
				if wantsDir && strings.HasSuffix(p, "/") {
					score += 10
				}
				cands = append(cands, cand{path: p, score: score})
			}
		}

		sort.Slice(cands, func(i, j int) bool {
			if cands[i].score == cands[j].score {
				return cands[i].path < cands[j].path
			}
			return cands[i].score > cands[j].score
		})

		limit := min(maxc, len(cands))
		out := make([]string, 0, limit)
		for i := range limit {
			out = append(out, cands[i].path)
		}
		return out
	}

	lq := strings.ToLower(query)
	wantsDir := strings.HasSuffix(query, "/")

	type cand struct {
		path  string
		score int
	}

	cands := make([]cand, 0, min(maxc, len(items)))
	for _, p := range items {
		if strings.Contains(strings.ToLower(p), lq) {
			score := 1 // Base score for any match
			// Boost score if query appears in basename
			basename := filepath.Base(strings.TrimSuffix(p, "/"))
			if strings.Contains(strings.ToLower(basename), lq) {
				score += 10
			}
			// Boost score for directories when query ends with "/"
			if wantsDir && strings.HasSuffix(p, "/") {
				score += 10
			}
			cands = append(cands, cand{path: p, score: score})
		}
	}

	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score == cands[j].score {
			return cands[i].path < cands[j].path
		}
		return cands[i].score > cands[j].score
	})

	limit := min(maxc, len(cands))
	out := make([]string, 0, limit)
	for i := range limit {
		out = append(out, cands[i].path)
	}
	return out
}
