package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	taAuthorize = iota
	taAuthorizeRemember
	taDeny
)

const maxAuthTextLines = 6

// ToolAuthPrompt is an inline, focused component to authorize a tool call.
// It is intentionally compact and suitable to be rendered within Chat instead of via a modal
// overlay.
type ToolAuthPrompt struct {
	width  int
	height int
	title  string
	text   string

	initialSelection int
	menuList         *MenuList
	onAuth           func(allow bool, remember bool) tea.Cmd
}

type ToolAuthPromptOption func(*ToolAuthPrompt)

func WithAuth(fn func(allow bool, remember bool) tea.Cmd) ToolAuthPromptOption {
	return func(m *ToolAuthPrompt) { m.onAuth = fn }
}

func WithDefaultAllow() func(*ToolAuthPrompt) {
	return func(tap *ToolAuthPrompt) {
		tap.initialSelection = taAuthorize
	}
}

func NewToolAuthPrompt(title, text string, opts ...ToolAuthPromptOption) *ToolAuthPrompt {
	items := []MenuItem{
		{ID: taAuthorize, Label: "Authorize", Description: "Authorize this tool call now."},
		{ID: taAuthorizeRemember, Label: "Authorize, and don't ask again", Description: "Remember this choice for this command."},
		{ID: taDeny, Label: "Deny", Description: "Disallow this tool and provide instructions."},
	}

	m := &ToolAuthPrompt{
		title:            title,
		text:             text,
		initialSelection: taDeny,
	}

	for _, o := range opts {
		o(m)
	}

	m.menuList = NewMenuList(items, m.initialSelection)
	m.menuList.ShowShortcuts = true
	return m
}

func (tap *ToolAuthPrompt) Init() tea.Cmd {
	hints := []Hint{
		{Keys: []string{"1", "2", "3"}, Desc: "choose"},
		{Keys: []string{"TAB", "S-Tab", "up", "down"}, Desc: "select"},
		{Key: "RET", Desc: "confirm"},
		{Key: "ESC", Desc: "deny"},
	}
	return Dispatch(PushHintBarMsg{Hints: hints})
}

func (tap *ToolAuthPrompt) Update(msg tea.Msg) (*ToolAuthPrompt, tea.Cmd) {
	switch t := msg.(type) {
	case tea.WindowSizeMsg:
		tap.width = t.Width
		tap.height = t.Height

	case MenuItemSelectedMsg:
		switch t.ID {
		case taAuthorize:
			return tap.respond(true, false)
		case taAuthorizeRemember:
			return tap.respond(true, true)
		case taDeny:
			return tap.respond(false, false)
		}
		return tap, nil

	case tea.KeyMsg:
		switch t.String() {
		case "y", "a":
			return tap.respond(true, false)
		case "n", "esc":
			return tap.respond(false, false)
		}
	}

	var cmd tea.Cmd
	tap.menuList, cmd = tap.menuList.Update(msg)
	return tap, cmd
}

func (tap *ToolAuthPrompt) View() string {
	header := styleSectionHd.Render("Authorize ") + styleToolName.Render(strings.ToLower(tap.title))

	cmd := func() string {
		if p := strings.TrimSpace(tap.text); p != "" {
			c, _ := ellipsisLines(p, maxAuthTextLines)
			return styleCommandPreview.Render(c)
		}
		return ""
	}()

	body := []string{
		header,
		cmd,
		tap.menuList.View(),
	}

	if status := tap.menuList.StatusLine(); status != "" {
		body = append(body, status)
	}

	return strings.Join(body, "\n")
}

func (tap *ToolAuthPrompt) respond(allow bool, remember bool) (*ToolAuthPrompt, tea.Cmd) {
	cmds := []tea.Cmd{Dispatch(PopHintBarMsg{})}
	if tap.onAuth != nil {
		cmds = append(cmds, tap.onAuth(allow, remember))
	}
	return tap, tea.Batch(cmds...)
}
