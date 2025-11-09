package tui

import (
	"regexp"
	"strings"
	"time"

	"log/slog"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/transcript"
)

const maxInputHeight = 10

type ChatView struct {
	width, height int
	input         *InputArea // input area component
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
		model: rm,
	}

	m.input = NewInputArea(m.handleSubmit, m.handleCancel)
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
	cv.input.SetUsage(cv.model.TokenUsage(), cv.model.MessageCounters())
	cv.focus = cv.input
	return cv.input.Enable()
}

func (cv *ChatView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		cv.width = msg.Width
		cv.height = msg.Height
		// Ensure input width is set before layout recalculation
		cv.input.SetWidth(cv.width)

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
		cv.input.SetUsage(cv.model.TokenUsage(), cv.model.MessageCounters())
		return cv, nil
	}

	cb := NewCmdBuilder()
	cb.Collect(func() (cmd tea.Cmd) {
		if cv.focus == nil {
			return nil
		}

		cv.focus, cmd = cv.focus.Update(msg)
		return cmd
	})

	return cv, cb.Batch()
}

func (cv *ChatView) View() string {
	blocks := make([]string, 0, 2)
	s := cv.buildOverlay()
	if s != "" {
		blocks = append(blocks, s)
	}

	if cv.focus != nil {
		s = cv.focus.View()
		if s != "" {
			blocks = append(blocks, s)
		}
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
	if content == "" {
		return ""
	}
	return content + "\n"
}
