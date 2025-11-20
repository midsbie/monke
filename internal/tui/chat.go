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
	transcript TranscriptModel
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

func NewChat(rm TranscriptModel, cursor HistoryNavigator, opts ...ChatOption) *Chat {
	c := &Chat{
		transcript: rm,
		stats:      NewStatsBar(),
	}
	c.input = NewInputArea(cursor, c.handleSubmit)
	c.renderer = NewTranscriptRenderer()

	for _, o := range opts {
		o(c)
	}

	if c.emit == nil {
		slog.Warn("Widget created without intent emitter; intents will be no-ops")
		c.emit = func(Intent) tea.Cmd { return nil }
	}

	return c
}

func (c *Chat) Init() tea.Cmd {
	return tea.Batch(c.stats.Init(), c.input.Init(), c.setUsage)
}

func (c *Chat) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch t := msg.(type) {
	case BeginTurnMsg:
		if c.spinner != nil {
			slog.Warn("Received begin turn message but turn already active")
		}

		c.auth = nil
		c.spinner = NewSpinner()
		return c, c.spinner.Init()

	case CancelTurnMsg:
		return c, c.emit(CancelTurnIntent{})

	case EndTurnMsg:
		if c.spinner == nil {
			slog.Warn("Received end of turn message but turn not active")
		}

		c.auth = nil
		c.spinner = nil
		return c, c.input.Focus()

	case RequestToolAuthMsg:
		if c.spinner == nil {
			slog.Warn("Received tool auth request but turn not active")
			return c, nil
		} else if c.auth != nil {
			slog.Warn("Received start of tool auth request but auth prompt already active")
		}

		handler := WithAuth(func(allow bool, remember bool) tea.Cmd {
			return tea.Batch(t.OnAuth(allow, remember), Dispatch(EndToolAuthRequestMsg{}))
		})
		c.auth = NewToolAuthPrompt(t.Name, t.PermissionText, handler)
		return c, c.auth.Init()

	case EndToolAuthRequestMsg:
		if c.auth == nil {
			slog.Warn("Received end of tool auth request but auth prompt not active")
			return c, nil
		}

		c.auth = nil

		if c.spinner == nil {
			slog.Warn("Received end of tool auth request but turn not active")
			return c, nil
		}

		return c, c.spinner.Tick

	case LiveRoundUpdatedMsg:
		return c, c.setUsage
	}

	cb := NewCmdBuilder()
	cb.Collect(func() (cmd tea.Cmd) {
		c.stats, cmd = c.stats.Update(msg)
		return cmd
	})
	cb.Collect(func() (cmd tea.Cmd) {
		if c.auth != nil {
			c.auth, cmd = c.auth.Update(msg)
		} else if c.spinner != nil {
			c.spinner, cmd = c.spinner.Update(msg)
		} else {
			c.input, cmd = c.input.Update(msg)
		}

		return cmd
	})

	return c, cb.Batch()
}

func (c *Chat) View() string {
	blocks := make([]string, 0, 3)
	s := c.buildOverlay()
	if s != "" {
		blocks = append(blocks, s)
	}

	if c.auth == nil {
		blocks = append(blocks, c.stats.View())
	}

	v := func() string {
		if c.auth != nil {
			return c.auth.View()
		} else if c.spinner != nil {
			return c.spinner.View()
		}
		return c.input.View()
	}()

	if v != "" {
		blocks = append(blocks, v)
	}
	return strings.Join(blocks, "\n")
}

func (c *Chat) handleSubmit(text string) tea.Cmd {
	s := strings.TrimSpace(text)
	if s == "" {
		return nil
	}

	// If slash-prefixed, forward input to app router if in form:
	//   /command subcommand ...
	if strings.HasPrefix(s, "/") {
		cmdRegex := regexp.MustCompile(`^/[A-Za-z]+(?:\s+.*)?$`)
		if cmdRegex.MatchString(s) {
			return c.emit(CommandLineIntent{Text: s})
		}
	}

	return c.emit(SubmitTextIntent{Text: s})
}

// buildOverlay constructs the live overlay from assistant stream and active tools.
func (c *Chat) buildOverlay() string {
	var prev transcript.Entry
	ov := strings.Builder{}
	if asst, ok := c.transcript.Round().AssistantResponse(); ok {
		s := strings.TrimSpace(asst)
		if s != "" {
			prev = c.transcript.History().Last()
			ae := transcript.NewAssistant(0, s, time.Now())
			ov.WriteString(c.renderer.Render(ae, prev))
			prev = ae
		}
	}

	t := c.transcript.Round().Tools()
	if len(t) > 0 {
		for _, e := range t {
			ov.WriteString(c.renderer.Render(e, prev))
			prev = e
		}

		ov.WriteString(styleToolSectionEnd.Render(""))
	}

	return ov.String()
}

func (c *Chat) setUsage() tea.Msg {
	return SetUsageMsg{
		Tokens:   c.transcript.TokenUsage(),
		Messages: c.transcript.MessageCounters(),
	}
}
