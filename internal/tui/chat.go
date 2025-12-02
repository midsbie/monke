package tui

import (
	"regexp"
	"strings"
	"time"

	"log/slog"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/transcript"
	"github.com/midsbie/monke/internal/workspace"
)

const (
	maxInputHeight       = 10
	durationTickInterval = 100 * time.Millisecond
)

type Chat struct {
	transcript TranscriptModel
	history    HistoryStore
	renderer   transcriptRenderer

	overlayView    string
	overlayDirty   bool
	onWidthChange  func(int)

	stats   tea.Model
	spinner *Spinner
	auth    *ToolAuthPrompt
	input   *InputArea

	turnStartTime *time.Time

	emit func(Intent) tea.Cmd
}

type ChatOption func(*Chat)

// WithIntentEmitter wires a function used to emit standardized intents to the app.
func WithIntentEmitter(fn func(Intent) tea.Cmd) ChatOption {
	return func(m *Chat) { m.emit = fn }
}

// WithTranscriptWidthSetter registers a callback that is invoked whenever the
// transcript renderer width changes (e.g., on window resize). This allows
// other components that render transcript content to stay in sync with the
// main chat renderer's width.
func WithTranscriptWidthSetter(fn func(int)) ChatOption {
	return func(m *Chat) { m.onWidthChange = fn }
}

func WithInitialWorkspace(ws *workspace.Workspace) ChatOption {
	return func(m *Chat) {
		if ws != nil && m != nil && m.input != nil {
			m.input.picker.SetWorkspace(ws)
		}
	}
}

func NewChat(rm TranscriptModel, cursor HistoryNavigator, opts ...ChatOption) *Chat {
	c := &Chat{
		transcript:   rm,
		stats:        NewStatsBar(),
		overlayDirty: true,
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
	case tea.WindowSizeMsg:
		c.renderer.SetWidth(t.Width)
		if c.onWidthChange != nil {
			c.onWidthChange(t.Width)
		}

	case BeginTurnMsg:
		if c.spinner != nil {
			slog.Warn("Received begin turn message but turn already active")
		}

		now := time.Now()
		c.turnStartTime = &now

		c.overlayView = ""
		c.overlayDirty = false

		c.auth = nil
		c.spinner = NewSpinner()
		return c, tea.Batch(
			c.spinner.Init(),
			c.tickDuration(),
		)

	case CancelTurnMsg:
		return c, c.emit(CancelTurnIntent{})

	case EndTurnMsg:
		if c.spinner == nil {
			slog.Warn("Received end of turn message but turn not active")
		}

		// Calculate final duration before clearing
		var finalDuration time.Duration
		if c.turnStartTime != nil {
			finalDuration = time.Since(*c.turnStartTime)
		}

		c.overlayView = ""
		c.overlayDirty = false

		c.auth = nil
		c.spinner = nil
		c.turnStartTime = nil

		return c, tea.Batch(
			c.input.Focus(),
			Dispatch(SetTurnDurationMsg{
				Duration: finalDuration,
				Active:   false,
			}),
		)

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
		c.auth = NewToolAuthPrompt(t.Name, t.Preview, handler)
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

	case TickDurationMsg:
		if c.turnStartTime != nil {
			duration := time.Since(*c.turnStartTime)
			c.overlayDirty = true
			return c, tea.Batch(
				Dispatch(SetTurnDurationMsg{
					Duration: duration,
					Active:   true,
				}),
				c.tickDuration(),
			)
		}
		return c, nil

	case LiveRoundUpdatedMsg:
		c.overlayDirty = true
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
	if !c.overlayDirty {
		return c.overlayView
	}

	entries := make([]transcript.Entry, 0, 2)

	if asst, ok := c.transcript.Round().AssistantResponse(); ok {
		s := strings.TrimSpace(asst)
		if s != "" {
			ae := transcript.NewAssistant(0, s, time.Now())
			entries = append(entries, ae)
		}
	}

	t := c.transcript.Round().Tools()
	if len(t) > 0 {
		tools := make([]transcript.Tool, 0, len(t))
		for _, e := range t {
			if te, ok := e.(transcript.Tool); ok {
				tools = append(tools, te)
			}
		}

		if len(tools) > 0 {
			block := transcript.NewToolBlock(0, tools)
			entries = append(entries, block)
		}
	}

	c.overlayDirty = false

	if len(entries) == 0 {
		c.overlayView = ""
		return c.overlayView
	}

	var ov strings.Builder
	for _, e := range entries {
		ov.WriteString(c.renderer.Render(e))
	}

	c.overlayView = ov.String()
	return c.overlayView
}

func (c *Chat) setUsage() tea.Msg {
	return SetUsageMsg{
		Tokens:   c.transcript.TokenUsage(),
		Messages: c.transcript.MessageCounters(),
	}
}

func (c *Chat) tickDuration() tea.Cmd {
	return tea.Tick(durationTickInterval, func(time.Time) tea.Msg {
		return TickDurationMsg{}
	})
}
