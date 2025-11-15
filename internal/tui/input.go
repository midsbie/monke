package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
)

type InputArea struct {
	keymap KeyMap
	cursor HistoryNavigator

	ta     textarea.Model
	picker *FilePicker

	onSubmit func(s string) tea.Cmd
}

func NewInputArea(cursor HistoryNavigator, onSubmit func(s string) tea.Cmd) *InputArea {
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
		cursor:   cursor,
		ta:       ta,
		picker:   NewFilePicker(nil),
		onSubmit: onSubmit,
	}
	return m
}

func (m *InputArea) Init() tea.Cmd {
	return tea.Batch(m.setHintBar, m.picker.Init())
}

func (m *InputArea) Update(msg tea.Msg) (*InputArea, tea.Cmd) {
	cb := NewCmdBuilder()
	lo := 0

	switch t := msg.(type) {
	case tea.WindowSizeMsg:
		m.ta.SetWidth(t.Width)

	case tea.KeyMsg:
		if m.picker.ShouldHandleKey(t) {
			var cmd tea.Cmd
			m.picker, cmd = m.picker.Update(msg)
			return m, cmd
		}

		switch {
		case key.Matches(t, m.keymap.HistoryPrev):
			if m.ta.Line() == 0 {
				m.cursor.SaveCurrent(m.ta.Value())
				if prev, ok := m.cursor.Prev(); ok {
					m.ta.SetValue(prev)
				}
				return m, nil
			}

		case key.Matches(t, m.keymap.HistoryNext):
			if m.ta.Line() == m.ta.LineCount()-1 {
				if next, ok := m.cursor.Next(); ok {
					m.ta.SetValue(next)
				}
				return m, nil
			}

		case key.Matches(t, m.keymap.InsertNewline):
			lo = 1

		case key.Matches(t, m.keymap.Cancel):
			m.ta.Reset()

		case key.Matches(t, m.keymap.Submit):
			s := m.ta.Value()
			m.Reset()
			if m.onSubmit != nil {
				return m, m.onSubmit(s)
			}
		}

	case CancelFilePickerMsg:
		m.cancelPicker()

	case SubmitFilePickerMsg:
		m.commitPicker(t.Selection)
	}

	l := m.ta.LineCount()
	m.ta.ShowLineNumbers = l > 1
	m.ta.SetHeight(min(l+lo, maxInputHeight))

	cb.Collect(func() (cmd tea.Cmd) {
		m.picker, cmd = m.picker.Update(msg)
		return cmd
	})

	cb.Collect(func() (cmd tea.Cmd) {
		m.ta, cmd = m.ta.Update(msg)
		return cmd
	})

	if _, query, ok := m.detectMentionAtCursor(); ok {
		if !m.picker.Active() {
			cb.Append(m.picker.Activate())
		}
		m.picker.SetQuery(query)
	} else if m.picker.Active() {
		m.picker.Deactivate()
		cb.Append(m.setHintBar)
	}

	return m, cb.Batch()
}

func (m *InputArea) View() string {
	input := m.ta.View()
	if m.picker.Active() {
		return RenderVertical(input, m.picker.View())
	}

	return input
}

func (m *InputArea) Focus() tea.Cmd {
	return tea.Batch(m.setHintBar, m.ta.Focus())
}

// Reset clears the textarea content and resets the history cursor.
func (m *InputArea) Reset() {
	m.ta.Reset()
	m.ta.SetHeight(1)
	m.cursor.Reset()
}

// SetWidth sets the width of the input area and textarea.
func (m *InputArea) SetWidth(w int) {
	m.ta.SetWidth(w)
}

func (m *InputArea) setHintBar() tea.Msg {
	if m.picker.Active() {
		return nil
	}

	hints := []Hint{
		{Key: m.keymap.Submit.Help().Key, Desc: "submit"},
		{Key: m.keymap.InsertNewline.Help().Key, Desc: "newline"},
		{Key: m.keymap.Cancel.Help().Key, Desc: "clear"},
		{Key: m.keymap.Quit.Help().Key, Desc: "quit"},
	}
	return SetHintBarMsg{Hints: hints}
}

func (m *InputArea) cancelPicker() {
	if !m.picker.Active() {
		return
	}

	at, query, ok := m.detectMentionAtCursor()
	if !ok {
		return
	}

	// Preserve the user's typed query and remove only the '@'.
	s := m.ta.Value()
	abs := m.cursorAbsIndex()
	end := max(at, at+len(query))
	committed := s[:at] + query + s[end+1:]
	m.ta.SetValue(committed)

	// Cursor should stay where it was, shifted left by one char due to '@' removal.
	newAbs := max(0, abs-1)
	lineStart := strings.LastIndexByte(committed[:newAbs], '\n') + 1
	col := max(0, newAbs-lineStart)
	m.ta.SetCursor(col)
}

func (m *InputArea) commitPicker(selection string) {
	if !m.picker.Active() {
		return
	}

	s := m.ta.Value()
	at, query, ok := m.detectMentionAtCursor()
	if !ok {
		return
	}

	atp1 := at + 1
	end := max(atp1, atp1+len(query))
	sep := func() string {
		if end < len(s) && s[end] != ' ' {
			return " "
		}
		return ""
	}()
	committed := s[:at] + selection + sep + s[end:]
	m.ta.SetValue(committed)

	newAbs := min(at+len(selection)+len(sep), len(committed))
	lineStart := strings.LastIndexByte(committed[:newAbs], '\n') + 1
	col := max(0, newAbs-lineStart)

	m.ta.SetCursor(col)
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
