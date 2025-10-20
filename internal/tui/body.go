package tui

import (
	"strings"

	"log/slog"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/transcript"
	"github.com/midsbie/monke/internal/types"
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
	renderer      transcriptRenderer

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
		slog.Warn("Body created without intent emitter; intents will be no-ops")
		m.emit = func(Intent) tea.Cmd { return nil }
	}

	return m
}

func (m *Body) Init() tea.Cmd {
	return m.applyDelta(m.rm.Snapshot().AsDelta())
}

func (m *Body) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cb := NewCmdBuilder()
	needsRecalc := false

	// Disabled as too noisy:
	// slog.Trace().Str("type", fmt.Sprintf("%T", msg)).Interface("message", msg).Msg("Body Update")

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		// Ensure input width is set before layout recalculation
		m.input.SetWidth(m.width)
		needsRecalc = true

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

	if needsRecalc {
		m.recalcLayout()
	}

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
			slog.Warn("Full delta update cannot contain updated entries", "count", len(d.Updated))
			d.Updated = nil
		}

		if !d.OpenAsstReset {
			slog.Warn("Full delta update must reset open assistant buffer")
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
			m.rendered = append(m.rendered, m.renderer.Render(e))
		}
		changed = true
	}

	if len(d.Updated) > 0 {
		for idx, e := range d.Updated {
			if idx < len(m.rendered) {
				m.rendered[idx] = m.renderer.Render(e)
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
		slog.Debug("Viewport content updated", "lines", m.last.lineCount)
	}

	return cb.Batch()
}

func (m *Body) composeContent() string {
	var parts []string
	if body := strings.Join(m.rendered, "\n"); body != "" {
		parts = append(parts, body)
	}

	if as := m.openAsstBuf.String(); as != "" {
		parts = append(parts, m.renderer.RenderAssistantChunk(as))
	}

	return strings.Join(parts, "\n")
}

func (m *Body) updateInput(msg tea.Msg) tea.Cmd {
	mi, cmd := m.input.Update(msg)
	m.input = mi.(*InputArea)
	return cmd
}

func (m *Body) recalcLayout() {
	if m.width < 1 || m.height < 1 {
		slog.Warn("Skipping layout recalculation due to zero dimension",
			"w", m.width, "h", m.height)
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

	slog.Debug("Layout recalculated",
		"size.w", m.width,
		"size.h", m.height,
		"modal", m.modal,
		"body.height", bodyH,
		"input.height", inputH,
		"input.line_count", func() int {
			if m.input != nil {
				return m.input.LineCount()
			}
			return -1
		}(),
		"content.line_count", lines)
}
