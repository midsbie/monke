package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/transcript"
	"github.com/rs/zerolog/log"
)

const maxInputHeight = 10

type Body struct {
	// Layout
	width, height int
	vp            viewport.Model // transcript
	input         *InputArea     // input area component
	modal         bool
	rm            transcript.ReadModel
	keys          KeyMap
	emit          func(Intent) tea.Cmd
	lastLines     int
}

type BodyOption func(*Body)

// WithIntentEmitter wires a function used to emit standardized intents to the app.
func WithIntentEmitter(fn func(Intent) tea.Cmd) BodyOption { return func(m *Body) { m.emit = fn } }

func NewBody(rm transcript.ReadModel, opts ...BodyOption) *Body {
	vp := viewport.New(80, 10)
	vp.SetContent("")

	m := &Body{
		vp:   vp,
		rm:   rm,
		keys: DefaultKeyMap(),
	}

	m.input = NewInputArea(m.handleSubmit)
	m.vp.SetContent("")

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

	case RedrawMsg:
		return m, m.refreshFromReadModel()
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

	if m.emit != nil {
		return m.emit(SubmitTextIntent{Text: s})
	}
	return nil
}

// Build from read model
func (m *Body) refreshFromReadModel() tea.Cmd {
	if m.rm == nil {
		return nil
	}

	var b StringBuilder

	snap := m.rm.Snapshot()
	for _, e := range snap.Items {
		switch v := e.(type) {
		case transcript.User:
			b.WriteLine(v.Text)

		case transcript.Assistant:
			b.WriteLine(v.Text)

		case transcript.Tool:
			switch v.State {
			case transcript.ToolPending, transcript.ToolRunning:
				var lb StringBuilder
				lb.Write("* " + v.Name)

				if v.Preview != "" {
					lb.Write(": " + v.Preview)
				}

				b.WriteLine(styleTool.Render(lb.String()))

			case transcript.ToolDone:
				var lb StringBuilder
				lb.Write("• [%s] ")
				lb.Write(v.Summary)

				if v.Ms > 0 {
					lb.Write(fmt.Sprintf("(%dms)", v.Ms))
				}

				b.WriteLine(styleTool.Render(lb.String()))
				b.WriteLine(v.Output)
			}

		case transcript.StatusEntry:
			var s string
			switch v.Code {
			case transcript.StatusDone:
				s = "[Done]"
			case transcript.StatusAgentStoppedMaxRounds:
				s = "[Stopped: max tool rounds exceeded]"
			case transcript.StatusCancelled:
				s = "[Cancelled]"
			case transcript.StatusInfo:
				fallthrough
			default:
				s = RenderVertical(v.Header, v.Body, v.Footer)
			}
			b.WriteLine(s)

		case transcript.SystemEntry:
			b.WriteLine(v.Text)

		case transcript.ErrorEntry:
			b.Write(styleError.Render("Error: "))
			b.WriteLine(v.Msg)
		}
	}

	if snap.OpenAssistant != "" {
		b.WriteLine(snap.OpenAssistant)
	}

	content := b.String()
	m.vp.SetContent(content)
	m.input.SetUsage(snap.Usage.In, snap.Usage.Out, snap.Usage.Cached, snap.Msgs.User, snap.Msgs.Asst, snap.Msgs.Tool)
	cmd := m.input.SetSpinner(snap.Busy)

	if content == "" {
		m.lastLines = 0
	} else {
		m.lastLines = strings.Count(content, "\n") + 1
	}

	m.recalcLayout()
	return cmd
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
	lines := m.lastLines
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
