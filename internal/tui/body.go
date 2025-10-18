package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/transcript"
	"github.com/midsbie/monke/internal/types"
	"github.com/rs/zerolog/log"
)

const maxInputHeight = 10

type snapshot struct {
	lineCount int
	tokens    types.TokenUsage
	messages  types.MessageCounters
	busy      bool
}

type Body struct {
	width, height int
	vp            viewport.Model // transcript
	input         *InputArea     // input area component
	modal         bool
	rm            transcript.ReadModel
	emit          func(Intent) tea.Cmd
	last          snapshot

	rendered    []string
	openAsstBuf strings.Builder
}

type BodyOption func(*Body)

// WithIntentEmitter wires a function used to emit standardized intents to the app.
func WithIntentEmitter(fn func(Intent) tea.Cmd) BodyOption { return func(m *Body) { m.emit = fn } }

func NewBody(rm transcript.ReadModel, opts ...BodyOption) *Body {
	m := &Body{
		vp: viewport.New(80, 0),
		rm: rm,
	}

	m.input = NewInputArea(m.handleSubmit, m.handleCancel)
	m.vp.SetContent("")

	for _, o := range opts {
		o(m)
	}

	if m.emit == nil {
		log.Warn().Msg("Body created without intent emitter; intents will be no-ops")
		m.emit = func(Intent) tea.Cmd { return nil }
	}

	return m
}

func (m *Body) Init() tea.Cmd {
	return m.applyDelta(m.rm.Snapshot().AsDelta())
}

func (m *Body) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cb := NewCmdBuilder()

	// Disabled as too noisy:
	// log.Trace().Str("type", fmt.Sprintf("%T", msg)).Interface("message", msg).Msg("Body Update")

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

	case ReadModelDeltaMsg:
		return m, m.applyDelta(msg.D)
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

	// If slash-prefixed, forward input to app router.
	if strings.HasPrefix(s, "/") {
		return m.emit(CommandLineIntent{Text: s})
	}

	return m.emit(SubmitTextIntent{Text: s})
}

func (m *Body) handleCancel() tea.Cmd {
	return m.emit(CancelTurnIntent{})
}

// Incremental updates from deltas
func (m *Body) applyDelta(d transcript.Delta) tea.Cmd {
	cb := NewCmdBuilder()
	changed := false

	// Full snapshot refresh replaces current content and open assistant buffer.
	if d.Full {
		if len(d.Updated) > 0 {
			log.Warn().Int("count", len(d.Updated)).Msg("Full delta update cannot contain updated entries")
			d.Updated = nil
		}

		if !d.OpenAsstReset {
			log.Warn().Msg("Full delta update must reset open assistant buffer")
			d.OpenAsstReset = true
		}

		m.rendered = m.rendered[:0]
		if cap(m.rendered) < len(d.Appended) {
			m.rendered = make([]string, 0, len(d.Appended))
		}

		// Always force viewport refresh
		changed = true
	}

	if len(d.Appended) > 0 {
		for _, e := range d.Appended {
			m.rendered = append(m.rendered, m.renderEntry(e))
		}
		changed = true
	}

	if len(d.Updated) > 0 {
		for idx, e := range d.Updated {
			if idx >= 0 && idx < len(m.rendered) {
				m.rendered[idx] = m.renderEntry(e)
				changed = true
			}
		}
	}

	if d.OpenAsstReset {
		m.openAsstBuf.Reset()
		changed = true
	}
	if d.OpenAsstAppend != "" {
		m.openAsstBuf.WriteString(d.OpenAsstAppend)
		changed = true
	}

	if d.Usage != nil {
		m.last.tokens = *d.Usage
	}
	if d.Msgs != nil {
		m.last.messages = *d.Msgs
	}
	if d.Usage != nil || d.Msgs != nil {
		m.input.SetUsage(m.last.tokens, m.last.messages)
	}

	nextBusy := (func() bool {
		if d.Busy == nil {
			return false
		}
		return *d.Busy
	})()
	if m.last.busy != nextBusy {
		m.last.busy = nextBusy
		cb.Append(m.input.SetSpinner(m.last.busy))
	}

	if changed {
		content := m.composeContent()
		m.vp.SetContent(content)
		m.last.lineCount = CountLines(content)
		m.recalcLayout()
		log.Trace().Int("lines", m.last.lineCount).Msg("Viewport content updated")
	}

	return cb.Batch()
}

func (m *Body) composeContent() string {
	body := strings.Join(m.rendered, "\n")
	if as := m.openAsstBuf.String(); as != "" {
		if body == "" {
			return as
		}
		return body + "\n" + as
	}
	return body
}

func (m *Body) renderEntry(e transcript.Entry) string {
	switch v := e.(type) {
	case transcript.User:
		if strings.HasPrefix(v.Text, "/") {
			return styleCommand.Render(v.Text)
		}
		return v.Text

	case transcript.Assistant:
		return v.Text

	case transcript.Tool:
		switch v.State {
		case transcript.ToolPending, transcript.ToolRunning:
			var lb StringBuilder
			lb.Write("* " + v.Name)
			if v.Preview != "" {
				lb.Write(": " + v.Preview)
			}
			return styleTool.Render(lb.String())

		case transcript.ToolDone, transcript.ToolCanceled:
			var lb StringBuilder
			lb.Write(fmt.Sprintf("• [%s] ", v.Name))
			lb.Write(v.Summary)
			ms := v.Duration().Milliseconds()
			if ms > 0 {
				lb.Write(fmt.Sprintf(" (%dms)", ms))
			}

			sb := StringBuilder{}
			sb.WriteLine(styleTool.Render(lb.String()))
			sb.Write(v.Output)
			return sb.String()

		default:
			log.Warn().Interface("entry", e).
				Interface("tool", v).
				Msg("Unknown tool state found while rendering transcript entry")
		}

	case transcript.StatusEntry:
		var s string
		switch v.StopReason {
		case types.StopReasonEndTurn:
			s = "[Done]"
		case types.StopReasonMaxTurnExceeded:
			s = "[Stopped]"
		case types.StopReasonCancelled:
			s = "[Cancelled]"
		case types.StopReasonUnknown:
			s = "[Unknown stop reason]"
		}
		return s

	case transcript.SystemEntry:
		return v.Text

	case transcript.ErrorEntry:
		var sb StringBuilder
		sb.Write(styleError.Render("Error: "))
		sb.Write(v.Msg)
		return sb.String()

	default:
		log.Warn().Interface("entry", e).
			Msg("Unknown type found while rendering transcript entry")
	}

	return ""
}

func (m *Body) updateInput(msg tea.Msg) tea.Cmd {
	var mi tea.Model
	var cmd tea.Cmd
	mi, cmd = m.input.Update(msg)
	m.input = mi.(*InputArea)
	return cmd
}

func (m *Body) recalcLayout() {
	if m.width < 1 || m.height < 1 {
		log.Warn().Int("w", m.width).Int("h", m.height).
			Msg("Skipping layout recalculation due to zero dimension")
		return
	}

	inputH := m.input.Height()
	maxBodyH := max(0, m.height-inputH)
	// Grow viewport only as content grows, up to available space
	lines := m.last.lineCount
	bodyH := min(maxBodyH, lines)
	if m.modal {
		bodyH = min(max(bodyH, 20), maxBodyH)
	}

	m.vp.Width = m.width
	m.vp.Height = bodyH

	log.Trace().
		Int("size.w", m.width).
		Int("size.h", m.height).
		Bool("modal", m.modal).
		Int("body.height", bodyH).
		Int("input.height", inputH).
		Int("input.line_count", func() int {
			if m.input != nil {
				return m.input.LineCount()
			}
			return -1
		}()).
		Int("content.line_count", lines).
		Msg("Layout recalculated")
}
