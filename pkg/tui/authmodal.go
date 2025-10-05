package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	miAuthorize = iota
	miAuthorizeRemember
	miDeny
)

type AuthModal struct {
	width    int
	height   int
	title    string
	preview  string
	scope    string
	risk     string // "READ-ONLY","WRITE","EXEC/NET"
	menuList *MenuList
	onAuth   func(allow bool) tea.Cmd
}

type AuthModalOption func(*AuthModal)

func WithAuth(fn func(allow bool) tea.Cmd) AuthModalOption {
	return func(m *AuthModal) { m.onAuth = fn }
}

func NewAuthModal(title, preview string, defaultAllow bool, opts ...AuthModalOption) *AuthModal {
	items := []MenuItem{
		{
			ID:          miAuthorize,
			Label:       "Authorize",
			Description: "Authorize this tool call now.",
		},
		{
			ID:          miAuthorizeRemember,
			Label:       "Authorize, and don't ask again",
			Description: "Remember this choice for this command.",
		},
		{
			ID:          miDeny,
			Label:       "Deny",
			Description: "Disallow this tool and provide instructions.",
		},
	}

	initialSelection := 0
	if !defaultAllow {
		initialSelection = 2
	}

	m := &AuthModal{
		title:    title,
		preview:  preview,
		scope:    "./",
		risk:     "READ-ONLY",
		menuList: NewMenuList(items, initialSelection),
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

	case MenuItemSelectedMsg:
		// Handle option selection from the OptionList
		switch msg.ID {
		case miAuthorize:
			return m.respond(true)
		case miAuthorizeRemember:
			// TODO: implement remember; respond with enum
			return m.respond(true)
		case miDeny:
			return m.respond(false)
		}
		return m, nil

	case tea.KeyMsg:
		// Handle modal-specific keys
		switch msg.String() {
		case "y":
			return m.respond(true)
		case "a":
			return m.respond(true)
		case "n", "esc":
			return m.respond(false)
		}
	}

	var cmd tea.Cmd
	m.menuList, cmd = m.menuList.Update(msg)
	return m, cmd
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

	// Render the option list
	menu := m.menuList.View()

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
		menu,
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
