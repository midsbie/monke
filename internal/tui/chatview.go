package tui

import (
	"strings"
	"time"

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

type ChatView struct {
	width, height int
	vp            viewport.Model // transcript
	input         *InputArea     // input area component
	modal         bool
	model         *transcript.TranscriptModel
	emit          func(Intent) tea.Cmd
	last          snapshot
	renderer      transcriptRenderer
}

type BodyOption func(*ChatView)

// WithIntentEmitter wires a function used to emit standardized intents to the app.
func WithIntentEmitter(fn func(Intent) tea.Cmd) BodyOption { return func(m *ChatView) { m.emit = fn } }

func NewChatView(rm *transcript.TranscriptModel, opts ...BodyOption) *ChatView {
	m := &ChatView{
		vp:    viewport.New(80, 0),
		model: rm,
	}

	m.input = NewInputArea(m.handleSubmit, m.handleCancel)
	m.vp.SetContent("")
	m.renderer = NewTranscriptRenderer()

	for _, o := range opts {
		o(m)
	}

	if m.emit == nil {
		slog.Warn("Body created without intent emitter; intents will be no-ops")
		m.emit = func(Intent) tea.Cmd { return nil }
	}

	return m
}

func (cv *ChatView) Init() tea.Cmd {
	overlay := cv.buildOverlay()
	cv.vp.SetContent(overlay)
	cv.last.lineCount = CountLines(overlay)
	cv.input.SetUsage(cv.model.TokenUsage(), cv.model.MessageCounters())
	busy := cv.overlayBusy()
	cv.last.busy = busy
	return cv.input.SetSpinner(busy)
}

func (cv *ChatView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cb := NewCmdBuilder()
	needsRecalc := false

	// Disabled as too noisy:
	// slog.Trace().Str("type", fmt.Sprintf("%T", msg)).Interface("message", msg).Msg("Body Update")

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		cv.width = msg.Width
		cv.height = msg.Height
		// Ensure input width is set before layout recalculation
		cv.input.SetWidth(cv.width)
		needsRecalc = true

	case tea.KeyMsg:
		if cv.modal {
			return cv, nil
		}

		cmd := cv.updateInput(msg)
		cv.recalcLayout()
		return cv, cmd

	case ModalChangeMsg:
		cv.modal = msg.Modal
		if msg.Modal {
			cv.input.Disable()
		} else {
			cv.input.Enable()
		}

		cv.recalcLayout()
		return cv, nil

	case HistoryPrintMsg:
		cb := NewCmdBuilder()
		for _, line := range msg.Lines {
			cb.Append(tea.Println(line))
		}
		return cv, cb.Batch()

	case LiveRoundUpdatedMsg:
		overlay := cv.buildOverlay()
		cv.vp.SetContent(overlay)
		cv.last.lineCount = CountLines(overlay)
		cv.recalcLayout()
		cb := NewCmdBuilder()
		cv.input.SetUsage(cv.model.TokenUsage(), cv.model.MessageCounters())
		busy := cv.overlayBusy()
		if cv.last.busy != busy {
			cv.last.busy = busy
			cb.Append(cv.input.SetSpinner(busy))
		}
		return cv, cb.Batch()
	}

	cb.Collect(func() (cmd tea.Cmd) {
		cv.vp, cmd = cv.vp.Update(msg)
		return cmd
	})
	cb.Collect(func() (cmd tea.Cmd) {
		return cv.updateInput(msg)
	})

	if needsRecalc {
		cv.recalcLayout()
	}

	return cv, cb.Batch()
}

func (cv *ChatView) View() string {
	body := cv.vp.View()
	inputView := cv.input.View()
	return RenderVertical(body, inputView)
}

func (cv *ChatView) handleSubmit(text string) tea.Cmd {
	s := strings.TrimSpace(text)
	if s == "" {
		return nil
	}

	// If slash-prefixed, forward input to app router.
	if strings.HasPrefix(s, "/") {
		return cv.emit(CommandLineIntent{Text: s})
	}

	return cv.emit(SubmitTextIntent{Text: s})
}

func (cv *ChatView) handleCancel() tea.Cmd {
	return cv.emit(CancelTurnIntent{})
}

// Incremental updates from deltas
func (cv *ChatView) applyDelta(d transcript.Delta) tea.Cmd {
	cb := NewCmdBuilder()

	if d.Usage != nil {
		cv.last.tokens = *d.Usage
	}
	if d.Msgs != nil {
		cv.last.messages = *d.Msgs
	}
	if d.Usage != nil || d.Msgs != nil {
		cv.input.SetUsage(cv.last.tokens, cv.last.messages)
	}

	nextBusy := d.Busy != nil && *d.Busy
	if cv.last.busy != nextBusy {
		cv.last.busy = nextBusy
		cb.Append(cv.input.SetSpinner(cv.last.busy))
	}

	cv.recalcLayout()
	slog.Debug("Viewport content updated", "lines", cv.last.lineCount)

	return cb.Batch()
}

func (cv *ChatView) updateInput(msg tea.Msg) tea.Cmd {
	mi, cmd := cv.input.Update(msg)
	cv.input = mi.(*InputArea)
	return cmd
}

// buildOverlay constructs the live overlay from assistant stream and active tools.
func (cv *ChatView) buildOverlay() string {
	var parts []string
	var prev transcript.Entry
	if n := cv.model.History().Len(); n > 0 {
		tail := cv.model.History().Snapshot(n-1, n)
		if len(tail) == 1 {
			prev = tail[0]
		}
	}

	if asst, ok := cv.model.Round().AssistantResponse(); ok && strings.TrimSpace(asst) != "" {
		ae := transcript.NewAssistant(0, strings.TrimSpace(asst), time.Now())
		parts = append(parts, cv.renderer.Render(ae, prev))
		prev = ae
	}

	for _, e := range cv.model.Round().Tools() {
		parts = append(parts, cv.renderer.Render(e, prev))
		prev = e
	}

	content := strings.Join(parts, "\n")
	cv.last.lineCount = CountLines(content)
	return content
}

// overlayBusy indicates whether the live overlay has work in progress.
func (cv *ChatView) overlayBusy() bool {
	if asst, ok := cv.model.Round().AssistantResponse(); ok && strings.TrimSpace(asst) != "" {
		return true
	}
	for _, e := range cv.model.Round().Tools() {
		if t, ok := e.(transcript.Tool); ok && t.State.IsRunning() {
			return true
		}
	}
	return false
}

func (cv *ChatView) recalcLayout() {
	if cv.width < 1 || cv.height < 1 {
		slog.Warn("Skipping layout recalculation due to zero dimension",
			"w", cv.width, "h", cv.height)
		return
	}

	inputH := cv.input.Height()
	maxBodyH := max(0, cv.height-inputH)
	// Grow viewport only as content grows, up to available space
	lines := cv.last.lineCount
	bodyH := min(maxBodyH, lines)
	if cv.modal {
		bodyH = min(max(bodyH, 20), maxBodyH)
	}

	cv.vp.Width = cv.width
	cv.vp.Height = bodyH
	cv.vp.GotoBottom()

	slog.Debug("Layout recalculated",
		"size.w", cv.width,
		"size.h", cv.height,
		"modal", cv.modal,
		"body.height", bodyH,
		"input.height", inputH,
		"input.line_count", func() int {
			if cv.input != nil {
				return cv.input.LineCount()
			}
			return -1
		}(),
		"content.line_count", lines)
}
