package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
)

// InputArea is a composite input component that renders a header with usage counts,
// a hint line, and a textarea. It implements tea.Model and exposes Enable/Disable
// to control interaction when a modal is active.
type InputArea struct {
	width   int
	enabled bool
	keymap  KeyMap

	ta       textarea.Model
	sp       spinner.Model
	spActive bool

	header string
	usage  struct {
		In, Out, Cached              int
		MsgsUser, MsgsAsst, MsgsTool int
	}

	onSubmit func(s string) tea.Cmd
}

func NewInputArea(onSubmit func(s string) tea.Cmd) *InputArea {
	ta := textarea.New()

	ta.Placeholder = "Ask Monke..."
	ta.ShowLineNumbers = false
	ta.SetWidth(80)
	ta.SetHeight(1)
	ta.MaxHeight = maxInputHeight
	ta.Focus()

	sp := spinner.New()
	sp.Spinner = spinner.Dot

	m := &InputArea{
		keymap:   DefaultKeyMap(),
		ta:       ta,
		sp:       sp,
		enabled:  true,
		onSubmit: onSubmit,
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
		if !m.enabled {
			return m, nil
		}

		switch {
		case key.Matches(t, m.keymap.Newline):
			// Must preempt height increase or the newline will not be visible.
			m.ta.SetHeight(m.ta.LineCount() + 1)
			m.ta.InsertString("\n")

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

	cb.Collect(func() (cmd tea.Cmd) {
		m.sp, cmd = m.sp.Update(msg)
		return cmd
	})

	return m, cb.Batch()
}

func (m *InputArea) View() string {
	header := m.header

	if m.spActive {
		// disabled -> waiting; enabled -> thinking
		label := func() string {
			if m.enabled {
				return "Thinking"
			}
			return "Waiting"
		}()

		header = m.sp.View() + " " + label + "\n" + header
		header = styleHeader.Render(header)
		return header
	}

	input := ""
	hint := ""

	if m.enabled {
		input = m.ta.View()
		hint = m.helpInputLine()
	}

	header = styleHeader.Render(header)
	return strings.Join([]string{header, input, hint}, "\n")
}

// Enable allows interaction with the input area (used when no modal is shown).
func (m *InputArea) Enable() { m.enabled = true }

// Disable prevents interaction with the input area (used when a modal is shown).
func (m *InputArea) Disable() { m.enabled = false }

// Value returns the current textarea content.
func (m *InputArea) Value() string { return m.ta.Value() }

// Reset clears the textarea content.
func (m *InputArea) Reset() { m.ta.Reset() }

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

func (m *InputArea) updateHeader() {
	m.header = fmt.Sprintf("[m:%d][a:%d][t:%d]  [i:%d][o:%d][c:%d]",
		m.usage.MsgsUser, m.usage.MsgsAsst, m.usage.MsgsTool,
		m.usage.In, m.usage.Out, m.usage.Cached,
	)
}

// SetUsage sets token usage and message counts.
func (m *InputArea) SetUsage(in, out, cached, msgsUser, msgsAsst, msgsTool int) {
	m.usage.In, m.usage.Out, m.usage.Cached = in, out, cached
	m.usage.MsgsUser, m.usage.MsgsAsst, m.usage.MsgsTool = msgsUser, msgsAsst, msgsTool
	m.updateHeader()
}

// SetSpinner toggles spinner state; returns a command to start ticking when enabling.
func (m *InputArea) SetSpinner(on bool) tea.Cmd {
	if on && !m.spActive {
		m.spActive = true
		return m.sp.Tick
	}
	if !on && m.spActive {
		m.spActive = false
		return nil
	}
	return nil
}

func (m *InputArea) helpInputLine() string {
	parts := []string{
		helpItem("RET", "submit"),
		helpItem("C-j", "newline"),
		helpItem("ESC", "clear"),
		helpItem("C-c", "quit"),
	}
	return styleHelp.Render("  " + strings.Join(parts, "   "))
}
