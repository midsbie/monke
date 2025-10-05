package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/rs/zerolog/log"
)

const maxInputHeight = 10

type Body struct {
	// Layout
	width, height int
	vp            viewport.Model // transcript
	ta            textarea.Model // input
	modal         bool

	// Data
	header     string
	transcript strings.Builder
	usage      struct {
		In, Out, Cached              int
		MsgsUser, MsgsAsst, MsgsTool int
	}

	// Keymap
	keys KeyMap

	// Spinner
	sp       spinner.Model
	spActive bool

	// Callbacks
	onSubmit func(s string) tea.Cmd
}

type BodyOption func(*Body)

func WithHeader(h string) BodyOption                  { return func(m *Body) { m.header = h } }
func WithSubmit(fn func(s string) tea.Cmd) BodyOption { return func(m *Body) { m.onSubmit = fn } }

func NewBody(opts ...BodyOption) *Body {
	ta := textarea.New()
	ta.Placeholder = "Ask Monke..."
	ta.ShowLineNumbers = false
	ta.SetWidth(80)
	ta.SetHeight(1)
	ta.MaxHeight = maxInputHeight
	ta.Focus()

	vp := viewport.New(80, 10)
	vp.SetContent("")

	m := &Body{
		vp:     vp,
		ta:     ta,
		keys:   DefaultKeyMap(),
		header: "",
	}

	m.appendTranscript(`Monke interactive session started

Type /help for a list of commands or just start asking questions.

`)

	// Spinner setup
	m.sp = spinner.New()
	m.sp.Spinner = spinner.Dot

	for _, o := range opts {
		o(m)
	}

	return m
}

func (m Body) Init() tea.Cmd {
	return nil
}

func (m *Body) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		m.recalcLayout()
		return m, nil

	case tea.KeyMsg:
		if m.modal {
			return m, nil
		}

		switch msg.String() {
		case "enter":
			s, err := m.appendTranscriptLn(m.ta.Value())
			if err != nil {
				return m, nil
			}

			// Commit user input to transcript
			m.usage.MsgsUser++
			m.ta.Reset()
			m.updateHeader()
			if m.onSubmit != nil {
				return m, m.onSubmit(s)
			}

			return m, nil
		case "ctrl+j":
			m.ta.InsertString("\n")
			m.recalcLayout()
			return m, nil
		case "esc":
			// Clear input on ESC when not in modal
			m.ta.Reset()
			m.recalcLayout()
			return m, nil
		}

		// Route others to children
		var cmd tea.Cmd
		m.ta, cmd = m.ta.Update(msg)
		m.recalcLayout()
		return m, cmd

	case ModalChangeMsg:
		m.modal = msg.Modal

	case AgentTextChunkMsg:
		if _, err := m.appendTranscriptLn(msg.Text); err != nil {
			m.vp.GotoBottom()
		}
		return m, nil

	case AgentTextDoneMsg:
		m.usage.MsgsAsst++
		m.updateHeader()
		return m, nil

	case UsageMsg:
		m.usage.In = msg.In
		m.usage.Out = msg.Out
		m.usage.Cached = msg.Cached
		m.updateHeader()
		return m, nil

	case ToolStartMsg:
		m.usage.MsgsTool++
		line := fmt.Sprintf("• %s", msg.Name)
		if msg.Preview != "" {
			line = fmt.Sprintf("• %s: %s", msg.Name, msg.Preview)
		}

		if _, err := m.appendTranscriptLn(styleTool.Render(line)); err != nil {
			m.updateHeader()
		}

		return m, nil

	case ToolEndMsg:
		line := fmt.Sprintf("  [Tool ended: %s]", msg.Name)
		if msg.Summary != "" {
			line = fmt.Sprintf("  [%s] %s", msg.Name, msg.Summary)
		}
		m.appendTranscriptLn(styleTool.Render(line))
		return m, nil

	case ToolAuthRequestMsg:
		m.modal = true
		return m, nil

	case ErrorMsg:
		m.appendTranscriptLn(styleError.Render("Error: ") + msg.Err.Error())
		return m, nil

	case StatusMsg:
		s := lipgloss.JoinVertical(lipgloss.Left, msg.Header, msg.Status, msg.Footer)
		m.appendTranscriptLn(s)
		return m, nil

	case SpinnerStartMsg:
		m.spActive = true
		return m, m.sp.Tick

	case SpinnerStopMsg:
		m.spActive = false
		return m, nil
	}

	// Delegate viewport updates by default
	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	if m.spActive {
		var scmd tea.Cmd
		m.sp, scmd = m.sp.Update(msg)
		if scmd != nil {
			if cmd == nil {
				cmd = scmd
			} else {
				cmd = tea.Batch(cmd, scmd)
			}
		}
	}
	return m, cmd
}

func (m *Body) View() string {
	header := m.header
	body := m.vp.View()

	var input, help string
	if m.spActive {
		label := (func() string {
			// When m.modal is true, input is not with the main view.
			if m.modal {
				return "Waiting"
			}
			return "Thinking"
		})()

		header = m.sp.View() + " " + label + "\n" + header
	} else if !m.modal {
		input = m.ta.View()
		help = m.helpInputLine()
	}

	header = styleHeader.Render(header)
	return strings.Join([]string{body, header, input, help}, "\n")
}

func (m *Body) recalcLayout() {
	if m.width <= 0 || m.height <= 0 {
		return
	}

	inputH := min(max(m.ta.LineCount(), 1), maxInputHeight)
	m.ta.SetHeight(inputH)
	m.ta.SetWidth(m.width)

	headerH := 1
	helpH := 1
	maxBodyH := max(m.height-headerH-inputH-helpH, 0)
	// Grow viewport only as content grows, up to available space
	lines := m.transcriptLineCount()
	bodyH := min(maxBodyH, lines)
	if m.modal {
		bodyH = min(maxBodyH, max(bodyH, 20))
	}

	m.vp.Width = m.width
	m.vp.Height = bodyH

	log.Debug().Msgf("recalcLayout: w=%d h=%d bodyH=%d inputH=%d lines=%d linecount=%d",
		m.width, m.height, bodyH, inputH, lines, m.ta.LineCount())
}

func (m *Body) appendTranscript(s string) {
	m.transcript.WriteString(s)
	m.vp.SetContent(m.transcript.String())
	m.recalcLayout()
}

func (m *Body) appendTranscriptLn(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errEmptyMessage
	}

	m.appendTranscript(s + "\n")
	return s, nil
}

func (m *Body) updateHeader() {
	m.header = fmt.Sprintf("[m:%d][a:%d][t:%d]  [i:%d][o:%d][c:%d]",
		m.usage.MsgsUser, m.usage.MsgsAsst, m.usage.MsgsTool, m.usage.In, m.usage.Out, m.usage.Cached)
}

// transcriptLineCount returns a simple count of lines in the transcript content,
// based on newline characters. This is an approximation and does not account for wrapping.
func (m *Body) transcriptLineCount() int {
	s := m.transcript.String()
	if s == "" {
		return 0
	}

	n := 1
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			n++
		}
	}
	return n
}

func (m *Body) helpInputLine() string {
	parts := []string{
		helpItem("RET", "submit"),
		helpItem("C-j", "newline"),
		helpItem("ESC", "clear"),
		helpItem("C-c", "quit"),
	}
	// spacing between items; final line tinted with styleHelp (acts as a base)
	return styleHelp.Render("  " + strings.Join(parts, "   "))
}
