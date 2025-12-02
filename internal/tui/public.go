package tui

import (
	"context"
	"log/slog"
	"strings"
	"sync/atomic"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/transcript"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/internal/workspace"
)

var globalKeyMap KeyMap

// Intent is a sum type for user intents emitted by the TUI.
type Intent interface{ isIntent() }
type HistoryCommandIntent interface{ GetText() string }

// Discrete intent types
type (
	SubmitTextIntent  struct{ Text string }
	CommandLineIntent struct{ Text string }
	QuitIntent        struct{}
	CancelTurnIntent  struct{}
)

func (SubmitTextIntent) isIntent() {}
func (i SubmitTextIntent) GetText() string {
	return i.Text
}

func (CommandLineIntent) isIntent() {}
func (i CommandLineIntent) GetText() string {
	return i.Text
}

func (QuitIntent) isIntent()       {}
func (CancelTurnIntent) isIntent() {}

// TranscriptModel abstracts the transcript model behavior, independent of the concrete
// implementation.
type TranscriptModel interface {
	// Close finalizes the model and releases resources.
	Close()

	// History returns a read-only view of committed transcript entries.
	History() transcript.HistoryReader

	// Round returns a read-only view of the live, in-progress round.
	Round() transcript.LiveRoundReader

	// TokenUsage returns the current token usage snapshot.
	TokenUsage() types.TokenUsage

	// MessageCounters returns the current message counters.
	MessageCounters() types.MessageCounters

	// Reset clears state and starts a new epoch.
	Reset()

	// Apply feeds an event into the transcript model state machine.
	Apply(ev events.Event)
}

// AppUI hides Bubble Tea details while exposing a stable facade.
type AppUI struct {
	p       *tea.Program
	intents chan Intent
	sink    *eventSink
	tm      TranscriptModel

	latestWidth atomic.Int32
	widthCh     chan struct{}
}

// New constructs the full TUI program and returns the facade.
func New(ws *workspace.Workspace, tm TranscriptModel, history HistoryStore) (*AppUI, error) {
	globalKeyMap = DefaultKeyMap()

	intents := make(chan Intent, 8)
	cursor := NewHistoryCursor(history)

	app := &AppUI{
		intents: intents,
		tm:      tm,
		widthCh: make(chan struct{}, 1),
	}

	chat := NewChat(
		tm,
		cursor,
		WithInitialWorkspace(ws),
		WithIntentEmitter(func(in Intent) tea.Cmd {
			return func() tea.Msg {
				switch t := in.(type) {
				case HistoryCommandIntent:
					history.Add(t.GetText())
					cursor.Reset()
				}

				intents <- in
				return nil
			}
		}),
		WithTranscriptWidthSetter(app.setWidth),
	)

	ui := NewRoot(chat, WithQuit(func() tea.Cmd {
		return func() tea.Msg {
			intents <- QuitIntent{}
			return tea.Quit()
		}
	}))

	p := tea.NewProgram(ui)
	app.p = p
	app.sink = &eventSink{p: p}

	return app, nil
}

// Run starts the Bubble Tea program and blocks until it exits.
func (u *AppUI) Run(ctx context.Context) error {
	go func() {
		<-ctx.Done()
		u.Close()
	}()

	go func() {
		r := NewTranscriptRenderer()
		updates := u.tm.History().Updates()

		var ps transcript.Stamp
		for {
			select {
			case _, ok := <-u.widthCh:
				if !ok {
					return
				}

				w := int(u.latestWidth.Load())
				if w > 0 {
					r.SetWidth(w)
				}

			case d, ok := <-updates:
				if !ok {
					return
				}

				var ents []transcript.Entry
				if d.Epoch != ps.Epoch {
					slog.Debug("Rendering new history snapshot epoch", "last", ps.Epoch, "current", d.Epoch)
					ents = u.tm.History().Snapshot(0, d.To)
				} else if d.To <= ps.To {
					slog.Warn("Received out-of-order history snapshot", "prev", ps, "delta", d)
					continue
				} else {
					slog.Debug("Rendering history snapshot", "prev", ps, "delta", d)
					ents = u.tm.History().Snapshot(ps.To, d.To)
				}

				ps = d
				lines := strings.Builder{}
				for _, e := range ents {
					lines.WriteString(r.Render(e))
				}

				s := lines.String()

				// Why print directly here?
				//
				// Historically we posted a custom HistoryPrintMsg to the program
				// and had Chat turn it into a tea.Printf command returned from
				// Update.  Bubble Tea executes batch commands concurrently (see
				// Program.execBatchMsg), so two Printf commands could complete out
				// of order under load.  On some rare occasions, that race rendered
				// content out of order.
				//
				// By printing directly from this goroutine via Program.Printf, we
				// avoid execBatchMsg concurrency.  Printing is serialized through
				// the program’s message/output handling, which removes the rare
				// out-of-order rendering observed when spamming inputs.  We also
				// strip trailing whitespace from each line to avoid
				// Glamour/Lipgloss right-padding producing lines that exceed the
				// terminal width and desynchronize Bubble Tea’s renderer.
				if s != "" {
					u.p.Printf("%s", sanitizeHistoryLines(s))
				}
			}
		}
	}()

	go func() {
		for range u.tm.Round().Updates() {
			u.p.Send(LiveRoundUpdatedMsg{})
		}
	}()

	_, err := u.p.Run()
	return err
}

// Events returns the event sink adapters use to forward domain/UI events.
func (u *AppUI) Events() *eventSink { return u.sink }

// Intents returns a channel of user intents emitted by the TUI.
func (u *AppUI) Intents() <-chan Intent { return u.intents }

// SubmitPrompt submits a text prompt programmatically (e.g., from custom commands).
func (u *AppUI) SubmitPrompt(text string) {
	u.intents <- SubmitTextIntent{Text: text}
}

func (u *AppUI) setWidth(width int) {
	if u.widthCh == nil {
		return
	}

	u.latestWidth.Store(int32(width))

	select {
	case u.widthCh <- struct{}{}:
	default:
	}
}

// sanitizeHistoryLines normalizes history output before printing via Program.Printf.
// Glamour and Lipgloss frequently pad lines with trailing spaces to a fixed width; Bubble Tea does
// not truncate printLineMessage content to the terminal width, so those padded lines can wrap
// unexpectedly and visually corrupt the TUI.  By stripping trailing horizontal whitespace per line
// we keep the logical and physical line counts in sync without altering layout semantics.
func sanitizeHistoryLines(s string) string {
	if s == "" {
		return s
	}

	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.Join(lines, "\n")
}

// eventSink implements Events by forwarding to program via message helpers.
type eventSink struct{ p *tea.Program }

func (e *eventSink) BeginTurn() {
	e.p.Send(BeginTurnMsg{})
}

func (e *eventSink) EndTurn() {
	e.p.Send(EndTurnMsg{})
}

func (e *eventSink) RequestToolAuth(name, preview string, respond func(allowed bool, remember bool)) {
	if respond == nil {
		return
	}

	msg := RequestToolAuthMsg{
		Name:    name,
		Preview: preview,
		OnAuth: func(allowed bool, remember bool) tea.Cmd {
			respond(allowed, remember)
			return nil
		},
	}
	e.p.Send(msg)
}

func (e *eventSink) WorkspaceChanged(ws *workspace.Workspace) {
	e.p.Send(WorkspaceChangedMsg{Workspace: ws})
}

// Close requests the Bubble Tea program to quit.
func (u *AppUI) Close() {
	u.tm.Close()
	u.p.Quit()
}
