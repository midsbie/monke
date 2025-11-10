package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/types"
	"log/slog"
)

// InputArea is a composite input component that renders a header with usage counts,
// a hint line, and a textarea. It implements tea.Model and exposes Enable/Disable
// to control interaction when a modal is active.
type InputArea struct {
	width  int
	keymap KeyMap

	ta textarea.Model
	sp *spinner.Model

	header string
	usage  struct {
		tokens   types.TokenUsage
		messages types.MessageCounters
	}

	onSubmit func(s string) tea.Cmd
	onCancel func() tea.Cmd
}

func NewInputArea(onSubmit func(s string) tea.Cmd, onCancel func() tea.Cmd) *InputArea {
	ta := textarea.New()

	ta.Placeholder = "Ask Monke..."
	ta.ShowLineNumbers = false
	ta.SetWidth(80)
	ta.SetHeight(1)
	ta.MaxHeight = maxInputHeight

	keymap := DefaultKeyMap()
	ta.KeyMap.WordBackward = keymap.WordBackward
	ta.KeyMap.WordForward = keymap.WordForward
	ta.KeyMap.InsertNewline = keymap.InsertNewline

	ta.Focus()

	m := &InputArea{
		keymap:   keymap,
		ta:       ta,
		onSubmit: onSubmit,
		onCancel: onCancel,
	}
	m.updateHeader()
	return m
}

func (m *InputArea) Init() tea.Cmd { return nil }

func (m *InputArea) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cb := NewCmdBuilder()

	switch t := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = t.Width
		m.ta.SetWidth(t.Width)
		return m, nil

	case tea.KeyMsg:
		if !m.isActive() {
			switch {
			case key.Matches(t, m.keymap.Cancel):
				if m.onCancel != nil {
					return m, m.onCancel()
				}

				slog.Debug("Cancel pressed but no onCancel handler set")
			}

			return m, nil
		}

		switch {
		case key.Matches(t, m.keymap.InsertNewline):
			// Must preempt height increase or the newline will not be visible.
			m.ta.SetHeight(m.ta.LineCount() + 1)
			// m.ta.InsertString("\n")

		case key.Matches(t, m.keymap.Cancel):
			m.ta.Reset()

		case key.Matches(t, m.keymap.Submit):
			s := m.ta.Value()
			m.Reset()
			if m.onSubmit != nil {
				return m, m.onSubmit(s)
			}
			return m, nil
		}

		var cmd tea.Cmd
		m.ta, cmd = m.ta.Update(t)
		// Setting the height to the current line count makes it auto-expand; behavior is
		// repeated for ctrl+j case.
		m.ta.SetHeight(m.ta.LineCount())
		return m, cmd

	}

	if m.sp != nil {
		cb.Collect(func() (cmd tea.Cmd) {
			*m.sp, cmd = m.sp.Update(msg)
			return cmd
		})
	}

	return m, cb.Batch()
}

func (m *InputArea) View() string {
	header := m.header
	input := ""
	hint := ""

	if m.sp == nil {
		input = m.ta.View()
		hint = m.helpInputLine()
	} else {
		header = header + "\n" + m.sp.View() + " Thinking"
		header = styleHeader.Render(header)
		return header
	}

	header = styleHeader.Render(header)
	return strings.Join([]string{header, input, hint}, "\n")
}

func (m *InputArea) Enable() tea.Cmd {
	slog.Debug("Enabling input")
	m.sp = nil
	return nil
}

func (m *InputArea) Disable() tea.Cmd {
	if m.sp != nil {
		return m.sp.Tick
	}

	slog.Debug("Disabling input")
	sp := spinner.New()
	m.sp = &sp
	m.sp.Spinner = spinner.Dot

	return m.sp.Tick
}

func (m *InputArea) Tick() tea.Cmd {
	if m.sp == nil {
		return nil
	}

	return m.sp.Tick
}

// Value returns the current textarea content.
func (m *InputArea) Value() string { return m.ta.Value() }

// Reset clears the textarea content.
func (m *InputArea) Reset() {
	m.ta.Reset()
	m.ta.SetHeight(1)
}

// InputHeight returns the current height of the component.
func (m *InputArea) Height() int {
	return 1 + min(maxInputHeight, max(1, m.ta.LineCount())) + 1
}

// LineCount returns the number of lines in the textarea.
func (m *InputArea) LineCount() int { return m.ta.LineCount() }

// SetWidth sets the width of the input area and textarea.
func (m *InputArea) SetWidth(w int) {
	m.width = w
	m.ta.SetWidth(w)
}

func (m *InputArea) isActive() bool {
	return m.sp == nil
}

func (m *InputArea) updateHeader() {
	m.header = fmt.Sprintf("[m:%d][a:%d][t:%d]  [i:%d][o:%d][c:%d]",
		m.usage.messages.User, m.usage.messages.Assistant, m.usage.messages.Tools,
		m.usage.tokens.Input, m.usage.tokens.Output, m.usage.tokens.Cached,
	)
}

// SetUsage sets token usage and message counts.
func (m *InputArea) SetUsage(tokens types.TokenUsage, messages types.MessageCounters) {
	m.usage.tokens = tokens
	m.usage.messages = messages
	m.updateHeader()
}

func (m *InputArea) helpInputLine() string {
	parts := []string{
		helpItem(m.keymap.Submit.Help().Key, "submit"),
		helpItem(m.keymap.InsertNewline.Help().Key, "newline"),
		helpItem(m.keymap.Cancel.Help().Key, "clear"),
		helpItem(m.keymap.Quit.Help().Key, "quit"),
	}
	return styleHelp.Render("  " + strings.Join(parts, "   "))
}
