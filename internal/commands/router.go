package commands

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/midsbie/monke/internal/client/stdio"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/transcript"
)

type Deps struct {
	Prompts *prompts.Loader
	Client  *stdio.Client
	Store   transcript.Store
	OnQuit  func()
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
	r.register("history", History)
	r.register("prompts", Prompts)
	r.register("quit", Quit)
	r.alias("q", "quit")
	r.alias("exit", "quit")
	r.register("clear", NotImplemented("Clear not yet implemented in client mode."))
	r.alias("new", "clear")
	r.alias("reset", "clear")
	r.register("stats", NotImplemented("Stats not yet implemented in client mode."))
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
		r.d.Store.Append(transcript.Error{At: time.Now(), Msg: fmt.Sprintf("Unknown command: /%s\nType /help for available commands.", cmd)})
		return nil
	}
	if err := h(ctx, args, r.d); err != nil {
		if ue, ok := err.(*UserError); ok {
			msg := ue.Public
			if msg == "" {
				msg = "Command failed."
			}
			r.d.Store.Append(transcript.Error{At: time.Now(), Msg: msg})
			return nil
		}
		r.d.Store.Append(transcript.Error{At: time.Now(), Msg: "Command failed. See logs for details."})
		return nil
	}
	return nil
}
