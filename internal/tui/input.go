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

	ta     textarea.Model
	sp     *spinner.Model
	picker *FilePicker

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

	keymap := DefaultKeyMap()
	ta.KeyMap.WordBackward = keymap.WordBackward
	ta.KeyMap.WordForward = keymap.WordForward
	ta.KeyMap.InsertNewline = keymap.InsertNewline

	ta.Focus()

	m := &InputArea{
		keymap:   keymap,
		ta:       ta,
		picker:   NewFilePicker(nil),
		onSubmit: onSubmit,
		onCancel: onCancel,
	}
	m.updateHeader()
	return m
}

func (m *InputArea) Init() tea.Cmd {
	return m.picker.Init()
}

func (m *InputArea) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cb := NewCmdBuilder()
	lo := 0

	switch t := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = t.Width
		m.ta.SetWidth(t.Width)

	case tea.KeyMsg:
		if m.sp != nil {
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
			m.picker.Deactivate()
			lo = 1

		case key.Matches(t, m.keymap.Cancel):
			// If picker active, cancel picker only; otherwise clear input.
			if !m.picker.Active() {
				m.ta.Reset()
			}

		case key.Matches(t, m.keymap.Submit):
			if !m.picker.Active() {
				s := m.ta.Value()
				m.Reset()
				if m.onSubmit != nil {
					return m, m.onSubmit(s)
				}
			}
		}

	case SubmitFilePickerMsg:
		m.commitPicker(t.Selection)
		return m, nil
	}

	l := m.ta.LineCount()
	m.ta.ShowLineNumbers = l > 1
	m.ta.SetHeight(min(l+lo, maxInputHeight))

	if m.sp != nil {
		cb.Collect(func() (cmd tea.Cmd) {
			*m.sp, cmd = m.sp.Update(msg)
			return cmd
		})
	}

	cb.Collect(func() (cmd tea.Cmd) {
		m.picker, cmd = m.picker.Update(msg)
		return cmd
	})

	cb.Collect(func() (cmd tea.Cmd) {
		m.ta, cmd = m.ta.Update(msg)
		return cmd
	})

	// Handle activation/cancellation after textarea processed input.
	if !m.picker.Active() {
		if _, query, ok := m.detectMentionAtCursor(); ok {
			m.picker.Activate()
			m.picker.SetQuery(query)
		}
	} else {
		// Recompute current mention and update filter; cancel if invalid or empty.
		if _, query, ok := m.detectMentionAtCursor(); ok {
			m.picker.SetQuery(query)
			if !m.picker.HasMatches() {
				m.picker.Deactivate()

			}
		} else {
			m.picker.Deactivate()

		}
	}

	return m, cb.Batch()
}

func (m *InputArea) View() string {
	header := m.header
	input := ""
	hint := ""

	if m.sp == nil {
		input = m.ta.View()
		if m.picker.Active() {
			hint = m.picker.Help()
			listView := m.picker.View()
			if listView != "" {
				input = strings.Join([]string{input, listView}, "\n")
			}
		} else {
			hint = m.help()
		}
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

// SetWidth sets the width of the input area and textarea.
func (m *InputArea) SetWidth(w int) {
	m.width = w
	m.ta.SetWidth(w)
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

func (m *InputArea) help() string {
	parts := []string{
		helpItem(m.keymap.Submit.Help().Key, "submit"),
		helpItem(m.keymap.InsertNewline.Help().Key, "newline"),
		helpItem(m.keymap.Cancel.Help().Key, "clear"),
		helpItem(m.keymap.Quit.Help().Key, "quit"),
	}
	return styleHelp.Render("  " + strings.Join(parts, "   "))
}

func (m *InputArea) commitPicker(selection string) {
	if !m.picker.Active() {
		return
	}

	// Compute current buffer and mention span from cursor
	s := m.ta.Value()
	at, query, ok := m.detectMentionAtCursor()
	if !ok {
		m.picker.Deactivate()
		return
	}

	atp1 := at + 1
	end := max(atp1, atp1+len(query))
	sep := func() string {
		if s[end] != ' ' {
			return " "
		}
		return ""
	}()
	committed := s[:at] + selection + sep + s[end:]
	m.ta.SetValue(committed)

	// Absolute index in committed where the cursor should land:
	// after the inserted selection (and optional separator)
	newAbs := at + len(selection) + len(sep)
	if newAbs > len(committed) {
		newAbs = len(committed)
	}

	// Map absolute offset -> column in its line.
	// Note: byte indices, assuming ASCII (same as your cursorAbsIndex helper).
	lineStart := strings.LastIndexByte(committed[:newAbs], '\n')
	if lineStart == -1 {
		lineStart = 0
	} else {
		lineStart++ // move past '\n'
	}
	col := max(0, newAbs-lineStart)

	m.ta.SetCursor(col)
	m.picker.Deactivate()
}

// detectMentionAtCursor finds an '@' immediately preceding the cursor without whitespace
// between and returns its absolute index and the typed query after it.
func (m *InputArea) detectMentionAtCursor() (int, string, bool) {
	s := m.ta.Value()
	if s == "" {
		return 0, "", false
	}

	abs := m.cursorAbsIndex()
	if abs < 0 || abs > len(s) {
		return 0, "", false
	}

	// Find the last '@' before the cursor
	at := strings.LastIndex(s[:abs], "@")
	if at < 0 {
		return 0, "", false
	}

	// Ensure no whitespace between '@' and cursor
	span := s[at+1 : abs]
	if strings.ContainsAny(span, " \t\n\r") {
		return 0, "", false
	}

	return at, span, true
}

// cursorAbsIndex returns the absolute rune index of the cursor position within the textarea value.
// Note: this assumes ASCII for correctness; mixed-width runes before the cursor may offset.
func (m *InputArea) cursorAbsIndex() int {
	s := m.ta.Value()
	row := m.ta.Line()
	li := m.ta.LineInfo()
	col := li.StartColumn + li.ColumnOffset
	// Count runes up to the start of the current row
	var idx int
	lines := strings.Split(s, "\n")
	for i := 0; i < row && i < len(lines); i++ {
		idx += len([]rune(lines[i])) + 1 // include newline
	}
	idx += col
	return idx
}
