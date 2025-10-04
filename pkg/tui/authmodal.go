package tui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type AuthModal struct {
	width  int
	height int

	title        string
	preview      string
	defaultAllow bool
	selected     int // 0=yes,1=remember,2=no+instructions
	scope        string
	risk         string // "READ-ONLY","WRITE","EXEC/NET"

	onAuth func(allow bool) tea.Cmd
}

type AuthModalOption func(*AuthModal)

func WithAuth(fn func(allow bool) tea.Cmd) AuthModalOption {
	return func(m *AuthModal) { m.onAuth = fn }
}

func NewAuthModal(title, preview string, defaultAllow bool, opts ...AuthModalOption) *AuthModal {
	m := &AuthModal{
		title:        title,
		preview:      preview,
		defaultAllow: defaultAllow,
		selected:     0,
		scope:        "./",
		risk:         "READ-ONLY",
	}
	if !defaultAllow {
		m.selected = 2
	}

	for _, o := range opts {
		o(m)
	}

	return m
}

func (m *AuthModal) Title() string {
	return "Authorize tool"
}

func (m AuthModal) Init() tea.Cmd {
	return nil
}

func (m *AuthModal) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case tea.KeyMsg:
		switch msg.String() {
		case "tab", "right", "down":
			if m.selected < 2 {
				m.selected++
			} else {
				m.selected = 0
			}
			return m, nil
		case "shift+tab", "left", "up":
			if m.selected > 0 {
				m.selected--
			} else {
				m.selected = 2
			}
			return m, nil
		case "enter":
			switch m.selected {
			case 0: // Allow
				return m.respond(true)
			case 1: // Allow and remember
				// TODO: implement remember; respond with enum
				return m.respond(true)
			case 2: // Deny
				return m.respond(false)
			}
		case "1", "y":
			return m.respond(true)
		case "2", "a":
			return m.respond(true)
		case "3", "n", "esc":
			return m.respond(false)
		}
	}

	return m, nil
}

func (m *AuthModal) View() string {
	// Sections
	tool := styleSectionHd.Render("Tool: ") + m.title
	purpose := styleSectionHd.Render("Purpose: ") + strings.TrimSpace(m.preview)
	scope := styleSectionHd.Render("Scope: ") + m.scope
	risk := styleSectionHd.Render("Risk: ") + m.badge()

	// Clamping command preview to 6 lines
	cmd := strings.TrimSpace(m.preview)
	if cmd == "" {
		cmd = "(no preview)"
	}
	cmdBody := styleMono.Render(cmd)

	opts := m.options()

	hint := []string{
		helpCombo([]string{"1", "2", "3"}, "choose"),
		helpCombo([]string{"TAB", "S-Tab", "up", "down"}, "select"),
		helpItem("RET", "confirm"),
		helpCombo([]string{"ESC", "n"}, "deny"),
	}
	hintLine := strings.Join(hint, "   ")

	body := strings.Join([]string{
		tool,
		purpose,
		scope,
		risk,
		"",
		styleSectionHd.Render("Command:"),
		cmdBody,
		"",
		styleSectionHd.Render("Options:"),
		opts,
		"",
		hintLine,
	}, "\n")

	return body
}

func (m *AuthModal) respond(allow bool) (*AuthModal, tea.Cmd) {
	cmds := []tea.Cmd{Dispatch(ModalChangeMsg{Modal: false})}

	if m.onAuth != nil {
		cmds = maybeAppend(cmds, m.onAuth(allow))
	}

	return m, tea.Batch(cmds...)
}

func (m AuthModal) badge() string {
	switch m.risk {
	case "READ-ONLY":
		return styleBadgeOK.Render(m.risk)
	case "WRITE":
		return styleBadgeWarn.Render(m.risk)
	case "EXEC/NET":
		return styleBadgeDanger.Render(m.risk)
	default:
		return styleBadge.Render(m.risk)
	}
}

func (m AuthModal) options() string {
	type row struct{ t, s string }
	rows := []row{
		{"Authorize", "Authorize this tool call now."},
		{"Authorize, and don’t ask again", "Remember this choice for this command."},
		{"Deny", "Disallow this tool and provide instructions."},
	}

	lines := make([]string, 0, len(rows)*2)
	var status string
	for i, r := range rows {
		sel := i == m.selected
		if sel {
			status = r.s
		}
		lines = append(lines, listOption(strconv.FormatInt(int64(i+1), 10), r.t, sel))
	}

	if status != "" {
		lines = append(lines, styleOptionSub.Render("\n"+status))
	}

	return strings.Join(lines, "\n")
}
