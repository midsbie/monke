package tui

import (
	"regexp"
	"strings"
	"time"

	"log/slog"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/transcript"
)

const maxInputHeight = 10

type ChatView struct {
	width, height int
	vp            viewport.Model // transcript
	input         *InputArea     // input area component
	lineCount     int
	model         *transcript.TranscriptModel
	emit          func(Intent) tea.Cmd
	renderer      transcriptRenderer
	// focus holds an inline, focused component (e.g., ToolAuthPrompt) which
	// takes over input and hint rendering when present.
	focus tea.Model
}

type ChatViewOption func(*ChatView)

// WithIntentEmitter wires a function used to emit standardized intents to the app.
func WithIntentEmitter(fn func(Intent) tea.Cmd) ChatViewOption {
	return func(m *ChatView) { m.emit = fn }
}

func NewChatView(rm *transcript.TranscriptModel, opts ...ChatViewOption) *ChatView {
	m := &ChatView{
		vp:    viewport.New(80, 0),
		model: rm,
	}

	m.input = NewInputArea(m.handleSubmit, m.handleCancel)
	m.vp.SetContent("")
	m.renderer = NewTranscriptRenderer()
	m.focus = m.input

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
	cv.input.SetUsage(cv.model.TokenUsage(), cv.model.MessageCounters())
	cv.focus = cv.input
	return cv.input.Enable()
}

func (cv *ChatView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	needsRecalc := false

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		cv.width = msg.Width
		cv.height = msg.Height
		// Ensure input width is set before layout recalculation
		cv.input.SetWidth(cv.width)
		needsRecalc = true

	case RequestToolAuthtMsg:
		cv.focus = NewToolAuthPrompt(msg.Name, msg.Preview, false, WithAuth(func(allow bool) tea.Cmd {
			return tea.Batch(msg.OnAuth(allow), Dispatch(EndToolAuthRequestMsg{}))
		}))
		return cv, nil

	case EndToolAuthRequestMsg:
		cv.focus = cv.input
		return cv, cv.input.Tick()

	case BeginTurnMsg:
		return cv, cv.input.Disable()

	case EndTurnMsg:
		cv.input.Enable()
		return cv, cv.input.Enable()

	case LiveRoundUpdatedMsg:
		cv.updateOverlay()
		cv.input.SetUsage(cv.model.TokenUsage(), cv.model.MessageCounters())
		return cv, nil
	}

	cb := NewCmdBuilder()
	cb.Collect(func() (cmd tea.Cmd) {
		cv.vp, cmd = cv.vp.Update(msg)
		return cmd
	})
	cb.Collect(func() (cmd tea.Cmd) {
		if cv.focus == nil {
			return nil
		}

		cv.focus, cmd = cv.focus.Update(msg)
		return cmd
	})

	if needsRecalc {
		cv.recalcLayout()
	}

	return cv, cb.Batch()
}

func (cv *ChatView) View() string {
	blocks := make([]string, 0, 2)
	if cv.lineCount > 0 {
		blocks = append(blocks, cv.vp.View())
	}

	if cv.focus != nil {
		blocks = append(blocks, cv.focus.View())
	}
	return strings.Join(blocks, "\n")
}

func (cv *ChatView) handleSubmit(text string) tea.Cmd {
	s := strings.TrimSpace(text)
	if s == "" {
		return nil
	}

	// If slash-prefixed, forward input to app router if in form:
	//   /command subcommand ...
	if strings.HasPrefix(s, "/") {
		cmdRegex := regexp.MustCompile(`^/[A-Za-z]+(?:\s+.*)?$`)
		if cmdRegex.MatchString(s) {
			return cv.emit(CommandLineIntent{Text: s})
		}
	}

	return cv.emit(SubmitTextIntent{Text: s})
}

func (cv *ChatView) handleCancel() tea.Cmd {
	return cv.emit(CancelTurnIntent{})
}

func (cv *ChatView) updateOverlay() {
	overlay := cv.buildOverlay()
	cv.vp.SetContent(overlay)
	cv.recalcLayout()
}

// buildOverlay constructs the live overlay from assistant stream and active tools.
func (cv *ChatView) buildOverlay() string {
	var parts []string
	var prev transcript.Entry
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
	cv.lineCount = CountLines(content)
	return content
}

func (cv *ChatView) recalcLayout() {
	if cv.width < 1 || cv.height < 1 {
		slog.Warn("Skipping layout recalculation due to zero dimension",
			"w", cv.width, "h", cv.height)
		return
	}

	inputH := 0
	if cv.focus != nil {
		type heightAware interface{ Height() int }
		if h, ok := cv.focus.(heightAware); ok {
			inputH = h.Height()
		} else {
			inputH = CountLines(cv.focus.View())
		}
	} else {
		inputH = cv.input.Height()
	}

	maxBodyH := max(0, cv.height-inputH)
	// Grow viewport only as content grows, up to available space
	lines := cv.lineCount
	bodyH := min(maxBodyH, lines)

	cv.vp.Width = cv.width
	cv.vp.Height = bodyH
	cv.vp.GotoBottom()

	slog.Debug("Layout recalculated",
		"size.w", cv.width,
		"size.h", cv.height,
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
