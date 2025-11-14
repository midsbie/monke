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

type Chat struct {
	transcript *transcript.TranscriptModel
	renderer   transcriptRenderer

	input *InputArea
	// focus holds an inline, focused component (e.g., InputArea or ToolAuthPrompt) which
	// takes over input and hint rendering when present.
	focus tea.Model

	emit func(Intent) tea.Cmd
}

type ChatOption func(*Chat)

// WithIntentEmitter wires a function used to emit standardized intents to the app.
func WithIntentEmitter(fn func(Intent) tea.Cmd) ChatOption {
	return func(m *Chat) { m.emit = fn }
}

func NewChat(rm *transcript.TranscriptModel, opts ...ChatOption) *Chat {
	m := &Chat{
		transcript: rm,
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

func (cv *Chat) Init() tea.Cmd {
	cb := NewCmdBuilder()
	cb.Append(cv.input.Init())
	cv.input.SetUsage(cv.transcript.TokenUsage(), cv.transcript.MessageCounters())
	cv.focus = cv.input
	cb.Append(cv.input.Enable())
	return cb.Batch()
}

func (cv *Chat) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case RequestToolAuthMsg:
		handler := WithAuth(func(allow bool, remember bool) tea.Cmd {
			return tea.Batch(msg.OnAuth(allow, remember), Dispatch(EndToolAuthRequestMsg{}))
		})
		cv.focus = NewToolAuthPrompt(msg.Name, msg.PermissionText, handler)
		return cv, cv.focus.Init()

	case EndToolAuthRequestMsg:
		cv.focus = cv.input
		return cv, cv.input.Tick()

	case BeginTurnMsg:
		return cv, cv.input.Disable()

	case EndTurnMsg:
		return cv, cv.input.Enable()

	case LiveRoundUpdatedMsg:
		cv.input.SetUsage(cv.transcript.TokenUsage(), cv.transcript.MessageCounters())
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

func (cv *Chat) View() string {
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

func (cv *Chat) handleSubmit(text string) tea.Cmd {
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

func (cv *Chat) handleCancel() tea.Cmd {
	return cv.emit(CancelTurnIntent{})
}

// buildOverlay constructs the live overlay from assistant stream and active tools.
func (cv *Chat) buildOverlay() string {
	var prev transcript.Entry
	ov := strings.Builder{}
	if asst, ok := cv.transcript.Round().AssistantResponse(); ok {
		s := strings.TrimSpace(asst)
		if s != "" {
			ae := transcript.NewAssistant(0, s, time.Now())
			ov.WriteString(cv.renderer.Render(ae, prev))
			prev = ae
		}
	}

	t := cv.transcript.Round().Tools()
	if len(t) > 0 {
		for _, e := range t {
			ov.WriteString(cv.renderer.Render(e, prev))
			prev = e
		}

		ov.WriteString(styleToolSectionEnd.Render(""))
	}

	return ov.String()
}
