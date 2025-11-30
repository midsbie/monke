package tui

import (
	"log/slog"
	"strings"
	"unicode"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

type disarmClearInputMsg struct{}

type InputArea struct {
	cursor HistoryNavigator

	ta         textarea.Model
	picker     *FilePicker
	clearGuard ConfirmGuard

	onSubmit func(s string) tea.Cmd
}

func NewInputArea(cursor HistoryNavigator, onSubmit func(s string) tea.Cmd) *InputArea {
	ta := textarea.New()

	ta.Placeholder = "Ask Monke..."
	ta.SetWidth(80)
	ta.SetHeight(1)
	ta.ShowLineNumbers = false

	keymap := DefaultKeyMap()
	ta.KeyMap.WordBackward = keymap.WordBackward
	ta.KeyMap.WordForward = keymap.WordForward
	ta.KeyMap.InsertNewline = keymap.InsertNewline

	ta.Focus()

	m := &InputArea{
		cursor:     cursor,
		ta:         ta,
		picker:     NewFilePicker(nil),
		clearGuard: NewConfirmGuard(clearInputConfirmDuration, disarmClearInputMsg{}),
		onSubmit:   onSubmit,
	}
	return m
}

func (ia *InputArea) Init() tea.Cmd {
	return tea.Batch(ia.setHintBar, ia.picker.Init())
}

func (ia *InputArea) Update(msg tea.Msg) (*InputArea, tea.Cmd) {
	cb := NewCmdBuilder()

	switch t := msg.(type) {
	case tea.WindowSizeMsg:
		ia.ta.SetWidth(t.Width)
		ia.ta.MaxWidth = t.Width

	case WorkspaceChangedMsg:
		if t.Workspace != nil {
			ia.picker.SetWorkspace(t.Workspace)
		}
		return ia, nil

	case tea.KeyMsg:
		if ia.picker.ShouldHandleKey(t) {
			var cmd tea.Cmd
			ia.picker, cmd = ia.picker.Update(msg)
			return ia, cmd
		}

		switch {
		case key.Matches(t, ia.ta.KeyMap.LineStart):
			ia.moveToVisualLineStart()
			return ia, nil

		case key.Matches(t, ia.ta.KeyMap.LineEnd):
			ia.moveToVisualLineEnd()
			return ia, nil

		case key.Matches(t, ia.ta.KeyMap.Paste):
			// Handle paste ourselves instead of using textarea's built-in paste
			// handler.  Textarea's paste is async: it returns a Paste() command which
			// later sends a private pasteMsg. This makes it impossible to reposition
			// the cursor at the right time since we'd check before the text is actually
			// inserted. Handling paste synchronously means we can insert the content,
			// then immediately reposition the cursor to prevent horizontal scrolling
			// while maintaining the same relative position within a wrapped
			// line.  Regrettable but necessary.
			ia.handlePaste()
			return ia, nil

		case key.Matches(t, globalKeyMap.HistoryPrev):
			if ia.ta.Line() == 0 && ia.ta.LineInfo().RowOffset == 0 {
				ia.cursor.SaveCurrent(ia.ta.Value())
				if prev, ok := ia.cursor.Prev(); ok {
					ia.ta.SetHeight(maxInputHeight)
					ia.ta.SetValue(prev)
					return ia, tea.Sequence(
						Dispatch(ia.ta.KeyMap.InputBegin),
						Dispatch(ia.ta.KeyMap.InputEnd))

				}
				return ia, nil
			}

		case key.Matches(t, globalKeyMap.HistoryNext):
			li := ia.ta.LineInfo()
			if ia.ta.Line() == ia.ta.LineCount()-1 && li.RowOffset == li.Height-1 {
				if next, ok := ia.cursor.Next(); ok {
					ia.ta.SetValue(next)
				}
			}

		case key.Matches(t, globalKeyMap.InsertNewline):
			// Must set height ahead of call to Update to prevent incorrect cursor
			// positioning. Add 1 to visual height to account for the new line.
			ia.ta.SetHeight(min(ia.visualHeight()+1, maxInputHeight))

		case key.Matches(t, globalKeyMap.Cancel):
			if ia.ta.Value() == "" {
				return ia, nil
			}

			if ia.clearGuard.Armed() {
				// second ESC: actually clear
				ia.ta.Reset()
				ia.clearGuard.Disarm()
				return ia, Dispatch(ClearOverlayStatusMsg{ID: statusIDClearInput})
			}

			// first ESC: arm + show hint + start timer
			tickCmd := ia.clearGuard.Arm()
			return ia, tea.Batch(
				Dispatch(SetOverlayStatusMsg{
					ID: statusIDClearInput,
					Components: []StatusComponent{
						Text("Hit "), Key("Esc"), Text(" again to clear input"),
					},
				}),
				tickCmd,
			)

		case key.Matches(t, globalKeyMap.Submit):
			s := ia.ta.Value()
			ia.Reset()
			if ia.onSubmit != nil {
				return ia, ia.onSubmit(s)
			}
		}

	case CancelFilePickerMsg:
		ia.cancelPicker()

	case SubmitFilePickerMsg:
		ia.commitPicker(t.Selection)

	case disarmClearInputMsg:
		ia.clearGuard.Disarm()
		return ia, Dispatch(ClearOverlayStatusMsg{ID: statusIDClearInput})
	}

	cb.Collect(func() (cmd tea.Cmd) {
		ia.picker, cmd = ia.picker.Update(msg)
		return cmd
	})

	cb.Collect(func() (cmd tea.Cmd) {
		ia.ta, cmd = ia.ta.Update(msg)
		return cmd
	})

	// Auto-size text area vertically based on visual height (including wrapped lines)
	h := ia.visualHeight()

	ia.ta.SetHeight(min(h, maxInputHeight))

	if _, query, ok := ia.detectMentionAtCursor(); ok {
		if !ia.picker.Active() {
			cb.Append(ia.picker.Activate())
		}
		ia.picker.SetQuery(query)
	} else if ia.picker.Active() {
		cb.Append(ia.picker.Deactivate())
	}

	return ia, cb.Batch()
}

func (ia *InputArea) View() string {
	input := ia.ta.View()
	if ia.picker.Active() {
		return RenderVertical(input, ia.picker.View())
	}

	return input
}

func (ia *InputArea) Focus() tea.Cmd {
	return tea.Batch(ia.setHintBar, ia.ta.Focus())
}

// Reset clears the textarea content and resets the history cursor.
func (ia *InputArea) Reset() {
	ia.ta.Reset()
	ia.ta.SetHeight(1)
	ia.cursor.Reset()
}

func (ia *InputArea) setHintBar() tea.Msg {
	if ia.picker.Active() {
		return nil
	}

	hints := []Hint{
		{Key: globalKeyMap.Submit.Help().Key, Desc: "submit"},
		{Key: globalKeyMap.InsertNewline.Help().Key, Desc: "newline"},
		{Key: globalKeyMap.Cancel.Help().Key, Desc: "clear"},
		{Key: globalKeyMap.Quit.Help().Key, Desc: "quit"},
	}
	return SetHintBarMsg{Hints: hints}
}

func (ia *InputArea) cancelPicker() {
	if !ia.picker.Active() {
		return
	}

	at, query, ok := ia.detectMentionAtCursor()
	if !ok {
		return
	}

	// Preserve the user's typed query and remove only the '@'.
	s := ia.ta.Value()
	abs := ia.cursorAbsIndex()
	end := max(at, at+len(query))
	committed := s[:at] + query + s[end+1:]
	ia.setValue(committed, abs-1)
}

func (ia *InputArea) commitPicker(selection string) {
	if !ia.picker.Active() {
		return
	}

	s := ia.ta.Value()
	at, query, ok := ia.detectMentionAtCursor()
	if !ok {
		return
	}

	start := min(at+1, len(s))
	end := min(at+1+len(query), len(s))

	committed := s[:start] + selection
	if end >= len(s) || s[end] != ' ' {
		committed += " "
	}
	committed += s[end:]

	ia.setValue(committed, min(at+2+len(selection), len(committed)))
}

func (ia *InputArea) setValue(v string, offset int) {
	line := ia.ta.Line() + 1
	ia.ta.SetValue(v)
	line = max(0, ia.ta.LineCount()-line)

	newAbs := max(0, offset)
	lineStart := strings.LastIndexByte(v[:newAbs], '\n') + 1
	col := max(0, newAbs-lineStart)

	// No primitive for setting the line
	for {
		line--
		if line < 0 {
			break
		}

		ia.ta.CursorUp()
	}
	ia.ta.SetCursor(col)
}

// detectMentionAtCursor finds an '@' immediately preceding the cursor without whitespace
// between and returns its absolute index and the typed query after it.
func (ia *InputArea) detectMentionAtCursor() (int, string, bool) {
	s := ia.ta.Value()
	if s == "" {
		return 0, "", false
	}

	abs := ia.cursorAbsIndex()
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

// cursorAbsIndex returns the absolute char index of the cursor position within the textarea value.
// Note: this assumes ASCII for correctness; mixed-width runes before the cursor may offset.
func (ia *InputArea) cursorAbsIndex() int {
	s := ia.ta.Value()
	row := ia.ta.Line()
	li := ia.ta.LineInfo()
	col := li.StartColumn + li.ColumnOffset
	// Count chars up to the start of the current row
	var idx int
	lines := strings.Split(s, "\n")
	for i := 0; i < row && i < len(lines); i++ {
		idx += len([]rune(lines[i])) + 1 // include newline
	}
	idx += col
	return idx
}

// handlePaste reads from clipboard and inserts content at cursor position, then repositions
// the cursor to prevent horizontal scrolling.
func (ia *InputArea) handlePaste() {
	// Read clipboard content
	content, err := clipboard.ReadAll()
	if err != nil {
		slog.Debug("paste failed to read clipboard", "error", err)
		return
	}

	if content == "" {
		return
	}

	// Preemptively make enough room for pasted content by expanding height to max allowed
	ia.ta.SetHeight(maxInputHeight)

	value := ia.ta.Value()
	cursorPos := ia.cursorAbsIndex()
	newValue := value[:cursorPos] + content + value[cursorPos:]

	// Set new value and calculate new cursor position in vertically auto-sized widget
	newCursorPos := cursorPos + len([]rune(content))
	ia.setValue(newValue, newCursorPos)
	h := ia.visualHeight()
	ia.ta.SetHeight(min(h, maxInputHeight))
	ia.repositionCursorIfNeeded()
}

// moveToVisualLineStart moves cursor to the start of the current visual wrapped line.
// Uses LineInfo.StartColumn which the textarea calculates based on actual wrapping logic.
func (ia *InputArea) moveToVisualLineStart() {
	li := ia.ta.LineInfo()
	ia.ta.SetCursor(li.StartColumn)
}

// moveToVisualLineEnd moves cursor to the end of the current visual wrapped line.
// Uses LineInfo.StartColumn and Width which the textarea calculates based on actual wrapping.
func (ia *InputArea) moveToVisualLineEnd() {
	li := ia.ta.LineInfo()
	if li.RowOffset == li.Height-1 {
		ia.ta.CursorEnd()
		return
	}

	// Width is the number of characters in the current visual row; move to last character of
	// this visual row.
	targetCol := li.StartColumn + li.Width - 1
	ia.ta.SetCursor(targetCol)
}

// repositionCursorIfNeeded moves the cursor to prevent horizontal scrolling while keeping it
// at the same relative position within a visual wrapped line.
func (ia *InputArea) repositionCursorIfNeeded() {
	width := ia.ta.Width()
	if width <= 0 {
		return
	}

	li := ia.ta.LineInfo()
	currentCol := li.StartColumn + li.ColumnOffset
	if currentCol >= width && li.Height == 1 {
		offsetInRow := currentCol % width
		ia.ta.SetCursor(offsetInRow)
	}
}

// visualHeight calculates the total visual height needed to display all content, mirroring
// textarea's internal wrap() logic.
func (ia *InputArea) visualHeight() int {
	value := ia.ta.Value()
	if value == "" {
		return 1
	}

	width := ia.ta.Width()
	if width <= 0 {
		// Fallback: don't try to be clever if width isn't known yet.
		return ia.ta.LineCount()
	}

	total := 0
	// Bubble textarea wraps *per physical line*; newlines are hard breaks.
	for line := range strings.SplitSeq(value, "\n") {
		total += wrappedRowCount([]rune(line), width)
	}

	return total
}

// wrappedRowCount returns how many visual rows a single physical line will occupy, using the exact
// same rules as textarea.wrap (word wrapping, spaces, double-width runes, trailing space
// behaviour).
func wrappedRowCount(runes []rune, width int) int {
	if width <= 0 {
		return 1
	}
	if len(runes) == 0 {
		return 1
	}

	rows := 1     // lines := [][]rune{{}}
	rowWidth := 0 // visual width of current row (StringWidth(lines[row]))
	word := make([]rune, 0, len(runes))
	spaces := 0

	for _, r := range runes {
		if unicode.IsSpace(r) {
			spaces++
		} else {
			word = append(word, r)
		}

		if spaces > 0 {
			// Flush "word + spaces" to current or next row, as in textarea.wrap.
			wordWidth := uniseg.StringWidth(string(word))
			if rowWidth+wordWidth+spaces > width {
				// New visual row
				rows++
				rowWidth = wordWidth + spaces
			} else {
				// Stay on current row
				rowWidth += wordWidth + spaces
			}
			spaces = 0
			word = word[:0]
		} else if len(word) > 0 {
			// textarea.wrap's double-width safeguard:
			// lastCharLen := rw.RuneWidth(word[len(word)-1])
			// if StringWidth(word) + lastCharLen > width { ... }
			last := word[len(word)-1]
			lastWidth := uniseg.StringWidth(string(last))
			wordWidth := uniseg.StringWidth(string(word))

			if wordWidth+lastWidth > width {
				if rowWidth > 0 {
					rows++
				}
				// This word becomes the content of the (possibly new) row
				rowWidth = wordWidth
				word = word[:0]
			}
		}
	}

	// Final flush of any remaining word/spaces, matching the >= logic of wrap:
	// if StringWidth(lines[row]) + StringWidth(word) + spaces >= width { new line } else { same line }
	wordWidth := uniseg.StringWidth(string(word))
	if rowWidth+wordWidth+spaces >= width {
		rows++
	}

	return rows
}
