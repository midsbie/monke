package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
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
	transcript *Transcript
	usage      struct {
		In, Out, Cached              int
		MsgsUser, MsgsAsst, MsgsTool int
	}

	// Keymap
	keys KeyMap

	// Spinner
	sp       spinner.Model
	spActive bool

	// Ticks
	tick int

	// Callbacks
	onSubmit func(s string) tea.Cmd
}

type BodyOption func(*Body)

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

	// Initialize transcript model and seed intro status
	m.transcript = NewTranscript()
	m.transcript.AddAssistantChunk(`Monke interactive session started

Type /help for a list of commands or just start asking questions.
`)
	m.transcript.CloseAssistant()
	m.vp.SetContent(m.transcript.Render(m.tick))

	// Spinner setup
	m.sp = spinner.New()
	m.sp.Spinner = spinner.Dot

	for _, o := range opts {
		o(m)
	}

	return m
}

func (m Body) Init() tea.Cmd {
	// Periodic tick drives per-tool spinner frames via Transcript.Render
	return tea.Tick(time.Millisecond*120, func(time.Time) tea.Msg { return TickMsg{} })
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
			s, err := m.transcript.AddUser(m.ta.Value())
			if err != nil {
				return m, nil
			}
			m.vp.SetContent(m.transcript.Render(m.tick))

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
		m.recalcLayout()

	case AgentTextChunkMsg:
		m.transcript.AddAssistantChunk(msg.Text)
		m.vp.SetContent(m.transcript.Render(m.tick))
		return m, nil

	case AgentTextDoneMsg:
		m.usage.MsgsAsst++
		m.transcript.CloseAssistant()
		m.vp.SetContent(m.transcript.Render(m.tick))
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
		m.transcript.StartTool(msg.CorrID, msg.Name, msg.Preview)
		m.vp.SetContent(m.transcript.Render(m.tick))
		m.updateHeader()
		return m, nil

	case ToolEndMsg:
		m.transcript.EndTool(msg.CorrID, msg.Name, msg.Summary, msg.Metrics)
		m.vp.SetContent(m.transcript.Render(m.tick))
		return m, nil

	case ToolAuthRequestMsg:
		m.modal = true
		return m, nil

	case ErrorMsg:
		m.transcript.AddError(msg.Err)
		m.vp.SetContent(m.transcript.Render(m.tick))
		return m, nil

	case StatusMsg:
		m.transcript.AddStatus(msg.Header, msg.Status, msg.Footer)
		m.vp.SetContent(m.transcript.Render(m.tick))
		return m, nil

	case SpinnerStartMsg:
		m.spActive = true
		return m, m.sp.Tick

	case SpinnerStopMsg:
		m.spActive = false
		return m, nil

	case TickMsg:
		m.tick++
		m.vp.SetContent(m.transcript.Render(m.tick))
		return m, tea.Tick(time.Millisecond*120, func(time.Time) tea.Msg { return TickMsg{} })
	}

	cb := NewCmdBuilder()
	cb.Collect(func() (cmd tea.Cmd) {
		m.vp, cmd = m.vp.Update(msg)
		return cmd
	})

	if m.spActive {
		cb.Collect(func() (cmd tea.Cmd) {
			m.sp, cmd = m.sp.Update(msg)
			return cmd
		})
	}

	return m, cb.Build()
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
	lines := m.transcript.LineCount(m.tick)
	bodyH := min(maxBodyH, lines)
	if m.modal {
		bodyH = min(maxBodyH, max(bodyH, 20))
	}

	m.vp.Width = m.width
	m.vp.Height = bodyH

	log.Debug().
		Int("s.w", m.width).
		Int("s.h", m.height).
		Bool("modal", m.modal).
		Int("header.height", headerH).
		Int("help.height", helpH).
		Int("body.height", bodyH).
		Int("lines", lines).
		Int("ta.count", m.ta.LineCount()).
		Int("ta.height", inputH).
		Msg("layout recalculated")
}

func (m *Body) updateHeader() {
	m.header = fmt.Sprintf("[m:%d][a:%d][t:%d]  [i:%d][o:%d][c:%d]",
		m.usage.MsgsUser, m.usage.MsgsAsst, m.usage.MsgsTool, m.usage.In, m.usage.Out, m.usage.Cached)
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
