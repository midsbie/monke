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
	history    HistoryStore
	renderer   transcriptRenderer

	stats   tea.Model
	spinner *Spinner
	auth    *ToolAuthPrompt
	input   *InputArea

	emit func(Intent) tea.Cmd
}

type ChatOption func(*Chat)

// WithIntentEmitter wires a function used to emit standardized intents to the app.
func WithIntentEmitter(fn func(Intent) tea.Cmd) ChatOption {
	return func(m *Chat) { m.emit = fn }
}

func NewChat(rm *transcript.TranscriptModel, cursor HistoryNavigator, opts ...ChatOption) *Chat {
	m := &Chat{
		transcript: rm,
		stats:      NewStatsBar(),
	}
	m.input = NewInputArea(cursor, m.handleSubmit)
	m.renderer = NewTranscriptRenderer()

	for _, o := range opts {
		o(m)
	}

	if m.emit == nil {
		slog.Warn("Widget created without intent emitter; intents will be no-ops")
		m.emit = func(Intent) tea.Cmd { return nil }
	}

	return m
}

func (cv *Chat) Init() tea.Cmd {
	return tea.Batch(cv.stats.Init(), cv.input.Init(), cv.setUsage)
}

func (cv *Chat) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch t := msg.(type) {
	case BeginTurnMsg:
		if cv.spinner != nil {
			slog.Warn("Received begin turn message but turn already active")
		}

		cv.auth = nil
		cv.spinner = NewSpinner()
		return cv, cv.spinner.Init()

	case CancelTurnMsg:
		return cv, cv.emit(CancelTurnIntent{})

	case EndTurnMsg:
		if cv.spinner == nil {
			slog.Warn("Received end of turn message but turn not active")
		}

		cv.auth = nil
		cv.spinner = nil
		return cv, cv.input.Focus()

	case RequestToolAuthMsg:
		if cv.spinner == nil {
			slog.Warn("Received tool auth request but turn not active")
			return cv, nil
		} else if cv.auth != nil {
			slog.Warn("Received start of tool auth request but auth prompt already active")
		}

		handler := WithAuth(func(allow bool, remember bool) tea.Cmd {
			return tea.Batch(t.OnAuth(allow, remember), Dispatch(EndToolAuthRequestMsg{}))
		})
		cv.auth = NewToolAuthPrompt(t.Name, t.PermissionText, handler)
		return cv, cv.auth.Init()

	case EndToolAuthRequestMsg:
		if cv.auth == nil {
			slog.Warn("Received end of tool auth request but auth prompt not active")
			return cv, nil
		}

		cv.auth = nil

		if cv.spinner == nil {
			slog.Warn("Received end of tool auth request but turn not active")
			return cv, nil
		}

		return cv, cv.spinner.Tick

	case LiveRoundUpdatedMsg:
		return cv, cv.setUsage
	}

	cb := NewCmdBuilder()
	cb.Collect(func() (cmd tea.Cmd) {
		cv.stats, cmd = cv.stats.Update(msg)
		return cmd
	})
	cb.Collect(func() (cmd tea.Cmd) {
		if cv.auth != nil {
			cv.auth, cmd = cv.auth.Update(msg)
		} else if cv.spinner != nil {
			cv.spinner, cmd = cv.spinner.Update(msg)
		} else {
			cv.input, cmd = cv.input.Update(msg)
		}

		return cmd
	})

	return cv, cb.Batch()
}

func (cv *Chat) View() string {
	blocks := make([]string, 0, 3)
	s := cv.buildOverlay()
	if s != "" {
		blocks = append(blocks, s)
	}

	if cv.auth == nil {
		blocks = append(blocks, cv.stats.View())
	}

	v := func() string {
		if cv.auth != nil {
			return cv.auth.View()
		} else if cv.spinner != nil {
			return cv.spinner.View()
		}
		return cv.input.View()
	}()

	if v != "" {
		blocks = append(blocks, v)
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

func (cv *Chat) setUsage() tea.Msg {
	return SetUsageMsg{
		Tokens:   cv.transcript.TokenUsage(),
		Messages: cv.transcript.MessageCounters(),
	}
}
