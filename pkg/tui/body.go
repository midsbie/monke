package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rs/zerolog/log"
)

const maxInputHeight = 10

type Body struct {
	// Layout
	width, height int
	vp            viewport.Model // transcript
	input         *InputArea     // input area component
	modal         bool
	transcript    *Transcript
	keys          KeyMap
	emit          func(Intent) tea.Cmd
}

type BodyOption func(*Body)

// WithIntentEmitter wires a function used to emit standardized intents to the app.
func WithIntentEmitter(fn func(Intent) tea.Cmd) BodyOption { return func(m *Body) { m.emit = fn } }

func NewBody(opts ...BodyOption) *Body {
	vp := viewport.New(80, 10)
	vp.SetContent("")

	m := &Body{
		vp:   vp,
		keys: DefaultKeyMap(),
	}

	m.input = NewInputArea(m.handleSubmit)
	// Initialize transcript model and seed intro status
	m.transcript = NewTranscript()
	m.transcript.AddSystem(`Monke interactive session started

Type /help for a list of commands or just start asking questions.
`)
	m.vp.SetContent(m.transcript.Render())

	for _, o := range opts {
		o(m)
	}
	return m
}

func (m Body) Init() tea.Cmd {
	return nil
}

func (m *Body) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cb := NewCmdBuilder()

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		// Ensure input width is set before layout recalculation
		m.input.SetWidth(m.width)
		m.recalcLayout()

	case tea.KeyMsg:
		if m.modal {
			return m, nil
		}

		cmd := m.updateInput(msg)
		m.recalcLayout()
		return m, cmd

	case ModalChangeMsg:
		m.modal = msg.Modal
		if msg.Modal {
			m.input.Disable()
		} else {
			m.input.Enable()
		}
		m.recalcLayout()
		return m, nil

	case AgentTextChunkMsg:
		m.transcript.AddAssistantChunk(msg.Text)
		m.refreshViewport()
		return m, nil

	case AgentTextDoneMsg:
		m.transcript.CloseAssistant()
		m.refreshViewport()
		return m, nil

	case ToolStartMsg:
		m.transcript.StartTool(msg.CorrID, msg.Name, msg.Preview)
		m.refreshViewport()
		return m, nil

	case ToolEndMsg:
		m.transcript.EndTool(msg.CorrID, msg.Name, msg.Summary, msg.Metrics)
		m.refreshViewport()
		return m, nil

	case ErrorMsg:
		m.transcript.AddError(msg.Err)
		m.refreshViewport()
		return m, nil

	case StatusMsg:
		m.transcript.AddStatus(msg.Header, msg.Status, msg.Footer)
		m.refreshViewport()
		return m, nil

	case SystemMsg:
		m.transcript.AddSystem(msg.Text)
		m.refreshViewport()
		return m, nil
	}

	cb.Collect(func() (cmd tea.Cmd) {
		m.vp, cmd = m.vp.Update(msg)
		return cmd
	})
	cb.Collect(func() (cmd tea.Cmd) {
		return m.updateInput(msg)
	})

	return m, cb.Batch()
}

func (m *Body) View() string {
	body := m.vp.View()
	inputView := m.input.View()
	return RenderVertical(body, inputView)
}

func (m *Body) handleSubmit(text string) tea.Cmd {
	s := strings.TrimSpace(text)
	if s == "" {
		return nil
	}

	// Slash-prefixed -> forward raw line to app router; UI does not parse
	if strings.HasPrefix(s, "/") {
		if m.emit != nil {
			return m.emit(CommandLineIntent{Text: s})
		}
		return nil
	}

	// Regular user message
	msg, err := m.transcript.AddUser(s)
	if err != nil {
		return nil
	}
	m.refreshViewport()
	if m.emit != nil {
		return m.emit(SubmitTextIntent{Text: msg})
	}
	return nil
}

// former UI-local command helpers removed; router owns command parsing

func (m *Body) refreshViewport() {
	m.vp.SetContent(m.transcript.Render())
	m.recalcLayout()
}

func (m *Body) updateInput(msg tea.Msg) tea.Cmd {
	var mi tea.Model
	var cmd tea.Cmd
	mi, cmd = m.input.Update(msg)
	m.input = mi.(*InputArea)
	return cmd
}

func (m *Body) recalcLayout() {
	if m.width <= 0 || m.height <= 0 {
		return
	}

	inputH := m.input.Height()
	maxBodyH := max(0, m.height-inputH)
	// Grow viewport only as content grows, up to available space
	lines := m.transcript.LineCount()
	bodyH := min(maxBodyH, lines)
	if m.modal {
		bodyH = min(max(bodyH, 20), maxBodyH)
	}

	m.vp.Width = m.width
	m.vp.Height = bodyH

	log.Debug().
		Int("s.w", m.width).
		Int("s.h", m.height).
		Bool("modal", m.modal).
		Int("height.input", inputH).
		Int("height.body", bodyH).
		Int("lines", lines).
		Int("ta.count", func() int {
			if m.input != nil {
				return m.input.LineCount()
			}
			return 0
		}()).
		Int("ta.height", inputH).
		Msg("layout recalculated")
}
