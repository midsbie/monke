package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"
)

// Intent is a sum type for user intents emitted by the TUI.
type Intent interface{ isIntent() }

// Discrete intent types
type (
	SubmitTextIntent    struct{ Text string }
	CommandLineIntent   struct{ Text string }
	QuitIntent          struct{}
	ClearIntent         struct{}
	StatsIntent         struct{}
	PromptsListIntent   struct{}
	PromptsReloadIntent struct{}
)

func (SubmitTextIntent) isIntent()    {}
func (CommandLineIntent) isIntent()   {}
func (QuitIntent) isIntent()          {}
func (ClearIntent) isIntent()         {}
func (StatsIntent) isIntent()         {}
func (PromptsListIntent) isIntent()   {}
func (PromptsReloadIntent) isIntent() {}

// Events is a narrow sink for UI-facing events.
type Events interface {
	AgentTextChunk(text string)
	AgentTextDone()
	Usage(in, out, cached int)
	ToolStart(corrID, name, preview string)
	ToolEnd(corrID, name, summary string, ms int64, metrics map[string]int)
	Status(header, status, footer string)
	Error(err string)
	Spinner(on bool)
	ToolAuthRequest(name, preview string, respond func(allowed bool))
	System(text string)
}

// AppUI hides Bubble Tea details while exposing a stable facade.
type AppUI struct {
	p       *tea.Program
	intents chan Intent
	sink    *eventSink
}

// New constructs the full TUI program and returns the facade.
func New() (*AppUI, error) {
	intents := make(chan Intent, 8)

	// Build internals: Body and root UI; wire submit and quit to intents.
	body := NewBody(WithIntentEmitter(func(in Intent) tea.Cmd {
		// Forward normalized intents to the app
		return func() tea.Msg {
			intents <- in
			return nil
		}
	}))

	ui := NewUI(body, WithQuit(func() tea.Cmd {
		// Emit quit intent and exit the Bubble Tea program.
		return tea.Batch(
			func() tea.Msg { intents <- QuitIntent{}; return nil },
			tea.Quit,
		)
	}))

	// Construct program (alt screen for full-screen TUI)
	p := tea.NewProgram(ui, tea.WithAltScreen())

	return &AppUI{
		p:       p,
		intents: intents,
		sink:    &eventSink{p: p},
	}, nil
}

// Run starts the Bubble Tea program and blocks until it exits.
func (u *AppUI) Run(_ context.Context) error {
	// We keep ctx for future cancellation integration; Bubble Tea exits via Quit.
	_, err := u.p.Run()
	return err
}

// Events returns the event sink adapters use to forward domain/UI events.
func (u *AppUI) Events() Events { return u.sink }

// Intents returns a channel of user intents emitted by the TUI.
func (u *AppUI) Intents() <-chan Intent { return u.intents }

// eventSink implements Events by forwarding to program via message helpers.
type eventSink struct{ p *tea.Program }

func (e *eventSink) AgentTextChunk(text string) { SendText(e.p, text) }
func (e *eventSink) AgentTextDone()             { SendTextDone(e.p) }
func (e *eventSink) Usage(in, out, cached int)  { SendUsage(e.p, in, out, cached) }
func (e *eventSink) ToolStart(corrID, name, preview string) {
	SendToolStart(e.p, corrID, name, preview)
}
func (e *eventSink) ToolEnd(corrID, name, summary string, ms int64, metrics map[string]int) {
	SendToolEnd(e.p, corrID, name, summary, ms, metrics)
}
func (e *eventSink) Status(header, status, footer string) { SendStatus(e.p, header, status, footer) }
func (e *eventSink) Error(err string)                     { SendError(e.p, err) }
func (e *eventSink) Spinner(on bool) {
	if on {
		SendSpinnerStart(e.p)
	} else {
		SendSpinnerStop(e.p)
	}
}
func (e *eventSink) ToolAuthRequest(name, preview string, respond func(allowed bool)) {
	SendToolAuthRequest(e.p, name, preview, func(allowed bool) tea.Cmd {
		if respond != nil {
			respond(allowed)
		}
		return nil
	})
}
func (e *eventSink) System(text string) { SendSystem(e.p, text) }

// Close requests the Bubble Tea program to quit.
func (u *AppUI) Close() { u.p.Quit() }
