package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/transcript"
)

// Intent is a sum type for user intents emitted by the TUI.
type Intent interface{ isIntent() }

// Discrete intent types
type (
	SubmitTextIntent    struct{ Text string }
	CommandLineIntent   struct{ Text string }
	QuitIntent          struct{}
	CancelTurnIntent    struct{}
	ClearIntent         struct{}
	StatsIntent         struct{}
	PromptsListIntent   struct{}
	PromptsReloadIntent struct{}
)

func (SubmitTextIntent) isIntent()    {}
func (CommandLineIntent) isIntent()   {}
func (QuitIntent) isIntent()          {}
func (CancelTurnIntent) isIntent()    {}
func (ClearIntent) isIntent()         {}
func (StatsIntent) isIntent()         {}
func (PromptsListIntent) isIntent()   {}
func (PromptsReloadIntent) isIntent() {}

// Events is a narrow sink for UI-facing events.
type Events interface {
	ToolAuthRequest(name, preview string, respond func(allowed bool))
	CloseModal()
}

// AppUI hides Bubble Tea details while exposing a stable facade.
type AppUI struct {
	p       *tea.Program
	intents chan Intent
	sink    *eventSink
	rm      transcript.ReadModel
}

// New constructs the full TUI program and returns the facade.
func New(rm transcript.ReadModel) (*AppUI, error) {
	intents := make(chan Intent, 8)

	// Build internals: Body and root UI; wire submit and quit to intents.
	chat := NewChatView(rm, WithIntentEmitter(func(in Intent) tea.Cmd {
		// Forward normalized intents to the app
		return func() tea.Msg {
			intents <- in
			return nil
		}
	}))

	ui := NewUI(chat, WithQuit(func() tea.Cmd {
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
		rm:      rm,
	}, nil
}

// Run starts the Bubble Tea program and blocks until it exits.
func (u *AppUI) Run(ctx context.Context) error {
	// Listen for read-model updates and trigger redraws
	ch := u.rm.Subscribe(ctx)
	go func() {
		for d := range ch {
			if u.p != nil {
				u.p.Send(ReadModelDeltaMsg{D: d})
			}
		}
	}()

	_, err := u.p.Run()
	return err
}

// Events returns the event sink adapters use to forward domain/UI events.
func (u *AppUI) Events() Events { return u.sink }

// Intents returns a channel of user intents emitted by the TUI.
func (u *AppUI) Intents() <-chan Intent { return u.intents }

// eventSink implements Events by forwarding to program via message helpers.
type eventSink struct{ p *tea.Program }

func (e *eventSink) ToolAuthRequest(name, preview string, respond func(allowed bool)) {
	SendToolAuthRequest(e.p, name, preview, func(allowed bool) tea.Cmd {
		if respond != nil {
			respond(allowed)
		}
		return nil
	})
}

func (e *eventSink) CloseModal() { CloseModal(e.p) }

// no other event sink methods are required; transcript drives rendering

// Close requests the Bubble Tea program to quit.
func (u *AppUI) Close() { u.p.Quit() }
