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
	return m
}

func (m *ToolAuthPrompt) Init() tea.Cmd {
	hints := []Hint{
		{Keys: []string{"1", "2", "3"}, Desc: "choose"},
		{Keys: []string{"TAB", "S-Tab", "up", "down"}, Desc: "select"},
		{Key: "RET", Desc: "confirm"},
		{Key: "ESC", Desc: "deny"},
	}
	return Dispatch(SetHintBarMsg{Hints: hints})
}

func (m *ToolAuthPrompt) Update(msg tea.Msg) (*ToolAuthPrompt, tea.Cmd) {
	switch t := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = t.Width
		m.height = t.Height

	case MenuItemSelectedMsg:
		switch t.ID {
		case taAuthorize:
			return m.respond(true, false)
		case taAuthorizeRemember:
			return m.respond(true, true)
		case taDeny:
			return m.respond(false, false)
		}
		return m, nil

	case tea.KeyMsg:
		switch t.String() {
		case "y", "a":
			return m.respond(true, false)
		case "n", "esc":
			return m.respond(false, false)
		}
	}

	var cmd tea.Cmd
	m.menuList, cmd = m.menuList.Update(msg)
	return m, cmd
}

func (m *ToolAuthPrompt) View() string {
	header := styleSectionHd.Render("Authorize ") + styleToolName.Render(strings.ToLower(m.title))

	cmd := func() string {
		if p := strings.TrimSpace(m.text); p != "" {
			c, _ := ellipsisLines(p, maxAuthTextLines)
			return styleCommandPreview.Render(c)
		}
		return ""
	}()

	body := []string{
		header,
		cmd,
		m.menuList.View(),
	}

	if status := m.menuList.StatusLine(); status != "" {
		body = append(body, status)
	}

	return strings.Join(body, "\n")
}

func (m *ToolAuthPrompt) respond(allow bool, remember bool) (*ToolAuthPrompt, tea.Cmd) {
	cmds := []tea.Cmd{}
	if m.onAuth != nil {
		cmds = append(cmds, m.onAuth(allow, remember))
	}
	return m, tea.Batch(cmds...)
}
