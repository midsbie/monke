package commands

import (
	"context"
	"fmt"
	"strings"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/workspace"
)

// Publisher is a minimal event publisher dependency for commands.
type Publisher interface{ Publish(ev events.Event) error }

type Deps struct {
	Prompts           *prompts.Loader
	Bus               Publisher
	Workspace         *workspace.Workspace
	CustomCommands    []CustomCommand
	OnQuit            func()
	OnClear           func(context.Context) error
	OnWorkspaceChange func(context.Context, string) error
	OnSubmitPrompt    func(string)
}

type Handler func(ctx context.Context, args []string, d Deps) error

type Router struct {
	d Deps
	h map[string]Handler
}

func NewRouter(d Deps) *Router {
	r := &Router{d: d, h: make(map[string]Handler)}
	// Builtins
	r.register("help", Help)
	r.register("prompts", Prompts)
	r.register("quit", Quit)
	r.alias("q", "quit")
	r.alias("exit", "quit")
	r.register("clear", Clear)
	r.alias("new", "clear")
	r.alias("reset", "clear")
	r.register("workspace", Workspace)
	r.alias("ws", "workspace")

	// Register custom commands passed via Deps
	for _, cmd := range d.CustomCommands {
		r.register(cmd.Name, CustomCommandHandler(cmd))
		for _, alias := range cmd.Aliases {
			r.alias(alias, cmd.Name)
		}
	}

	return r
}

func (r *Router) register(name string, h Handler) { r.h[name] = h }
func (r *Router) alias(alias, name string)        { r.h[alias] = r.h[name] }

// Exec parses a slash command line and dispatches to a handler.
func (r *Router) Exec(ctx context.Context, line string) error {
	s := strings.TrimSpace(line)
	if after, ok := strings.CutPrefix(s, "/"); ok {
		s = after
	}
	if s == "" {
		return nil
	}

	parts := strings.Fields(s)
	cmd := strings.ToLower(parts[0])
	args := []string{}
	if len(parts) > 1 {
		args = parts[1:]
	}

	h, ok := r.h[cmd]
	if !ok {
		return r.d.Bus.Publish(events.NewError(
			events.ErrorCodeUnknown,
			events.ErrorSourceUser,
			fmt.Sprintf("Unknown command: /%s\nType /help for available commands.", cmd),
			"",
			nil,
		))
	}

	if err := h(ctx, args, r.d); err != nil {
		if ue, ok := err.(*UserError); ok {
			msg := ue.Public
			if msg == "" {
				msg = "Command failed."
			}

			return r.d.Bus.Publish(events.NewError(
				events.ErrorCodeUnknown,
				events.ErrorSourceUser,
				msg,
				"",
				nil,
			))
		}

		return r.d.Bus.Publish(events.NewError(
			events.ErrorCodeUnknown,
			events.ErrorSourceSystem,
			"Command failed. See logs for details.",
			"",
			nil,
		))
	}

	return nil
}
