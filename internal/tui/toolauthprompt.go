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

const maxAuthPreviewLines = 6

// ToolAuthPrompt is an inline, focused component to authorize a tool call.
// It is intentionally compact and suitable to be rendered within ChatView
// instead of via a modal overlay.
type ToolAuthPrompt struct {
	width   int
	height  int
	title   string
	preview string

	menuList *MenuList
	onAuth   func(allow bool) tea.Cmd
}

type ToolAuthPromptOption func(*ToolAuthPrompt)

func WithAuth(fn func(allow bool) tea.Cmd) ToolAuthPromptOption {
	return func(m *ToolAuthPrompt) { m.onAuth = fn }
}

func NewToolAuthPrompt(title, preview string, defaultAllow bool, opts ...ToolAuthPromptOption) *ToolAuthPrompt {
	items := []MenuItem{
		{ID: taAuthorize, Label: "Authorize", Description: "Authorize this tool call now."},
		{ID: taAuthorizeRemember, Label: "Authorize, and don't ask again", Description: "Remember this choice for this command."},
		{ID: taDeny, Label: "Deny", Description: "Disallow this tool and provide instructions."},
	}

	initialSelection := 0
	if !defaultAllow {
		initialSelection = 2
	}

	m := &ToolAuthPrompt{
		title:    title,
		preview:  preview,
		menuList: NewMenuList(items, initialSelection),
	}

	for _, o := range opts {
		o(m)
	}

	return m
}

func (m *ToolAuthPrompt) Init() tea.Cmd { return nil }

func (m *ToolAuthPrompt) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch t := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = t.Width
		m.height = t.Height

	case MenuItemSelectedMsg:
		switch t.ID {
		case taAuthorize:
			return m.respond(true)
		case taAuthorizeRemember:
			return m.respond(true)
		case taDeny:
			return m.respond(false)
		}
		return m, nil

	case tea.KeyMsg:
		switch t.String() {
		case "y", "a":
			return m.respond(true)
		case "n", "esc":
			return m.respond(false)
		}
	}

	var cmd tea.Cmd
	m.menuList, cmd = m.menuList.Update(msg)
	return m, cmd
}

// Height reports the number of lines rendered by the prompt. This is used by
// ChatView layout to compute the remaining viewport height.
func (m *ToolAuthPrompt) Height() int {
	return CountLines(m.View())
}

func (m *ToolAuthPrompt) View() string {
	// Compact inline rendering: single-line header, clamped preview, options, hint
	header := styleSectionHd.Render("Authorize ") + styleToolName.Render(strings.ToLower(m.title))

	cmd := styleCommandPreview.Render(func() string {
		if p := strings.TrimSpace(m.preview); p != "" {
			c, _ := ellipsisLines(p, maxAuthPreviewLines)
			return c
		}
		return "(no preview)"
	}())

	hint := []string{
		helpCombo([]string{"1", "2", "3"}, "choose"),
		helpCombo([]string{"TAB", "S-Tab", "up", "down"}, "select"),
		helpItem("RET", "confirm"),
		helpItem("ESC", "deny"),
	}
	hintLine := strings.Join(hint, "   ")

	// Minimal blank lines to suit inline presentation
	body := []string{
		header,
		cmd,
		styleSectionHd.Render("Options:"),
		m.menuList.View(),
		hintLine,
	}
	return strings.Join(body, "\n")
}

func (m *ToolAuthPrompt) respond(allow bool) (*ToolAuthPrompt, tea.Cmd) {
	cmds := []tea.Cmd{}
	if m.onAuth != nil {
		cmds = append(cmds, m.onAuth(allow))
	}
	return m, tea.Batch(cmds...)
}
