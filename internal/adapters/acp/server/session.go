package acp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	acp "github.com/coder/acp-go-sdk"
	"github.com/midsbie/monke/internal/app/agent"
	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/logging"
	"github.com/midsbie/monke/internal/mappings"
	"github.com/midsbie/monke/pkg/acp/server"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

var (
	_ server.ACPSession = (*SessionAdapter)(nil)

	// ErrUnimplemented indicates that the requested operation is not yet implemented.
	ErrUnimplemented = errors.New("not implemented")
)

// SessionAdapter implements the server.ACPSession interface and adapts a
// transport-agnostic core session to the ACP protocol.
type SessionAdapter struct {
	sess agent.ServerSession
	conn acp.Client
}

func NewSessionAdapter(sess agent.ServerSession, conn acp.Client) *SessionAdapter {
	return &SessionAdapter{
		sess: sess,
		conn: conn,
	}
}

func (s *SessionAdapter) ID() string { return s.sess.ID() }

func (s *SessionAdapter) Cancel() {
	s.sess.Cancel()
}

func (s *SessionAdapter) Close() error {
	return s.sess.Close()
}

func (s *SessionAdapter) Prompt(ctx context.Context, params acp.PromptRequest) (acp.PromptResponse, error) {
	userText := promptBlocksToText(params.Prompt)
	turn, err := s.sess.StartTurn(ctx, userText)
	if err != nil {
		return acp.PromptResponse{}, fmt.Errorf("failed to start turn: %w", err)
	}

	logger := logging.Sub("SessionAdapter.Prompt",
		func(l zerolog.Context) zerolog.Context { return l.Str("session_id", s.sess.ID()) })

	defer func() {
		logger.Info().Msg("Turn ending")
		turn.Cancel()
		_ = turn.Wait()
		logger.Debug().Msg("Turn ended")
	}()

	logger.Info().Msg("Started turn")
	for {
		select {
		case <-ctx.Done():
			turn.Cancel()
			res := turn.Wait()
			return acp.PromptResponse{StopReason: mappings.StopReasonToACP(res.StopReason)}, res.Err

		case ev, ok := <-turn.Events():
			if !ok {
				logger.Debug().Msg("Turn event channel closed")
				// Channel closed, turn is over.
				res := turn.Wait()
				logger.Debug().Interface("response", res).Msg("Returning turn response")
				return acp.PromptResponse{StopReason: mappings.StopReasonToACP(res.StopReason)}, res.Err
			}

			logger.Debug().Interface("event", ev).Msg("Received agent event")

			// Handle the event by sending an ACP update, continuing to process other
			// events even if handling fails.
			if err := s.handleEvent(ctx, string(params.SessionId), ev); err != nil {
				logger.Error().Err(err).Msg("Failed to handle agent event")
			}
		}
	}
}

func (s *SessionAdapter) SetMode(ctx context.Context, params acp.SetSessionModeRequest) error {
	return ErrUnimplemented
}

func (s *SessionAdapter) SetModel(ctx context.Context, params acp.SetSessionModelRequest) error {
	return ErrUnimplemented
}

func (s *SessionAdapter) handleEvent(ctx context.Context, sessionID string, ev events.Event) error {
	t, ok := ev.(events.Transportable)
	if !ok {
		// local-only events are intentionally not transported
		return nil
	}

	upd, meta := mappings.EventToACPUpdate(t)
	if upd == nil {
		log.Warn().Interface("event", ev).Msg("Unhandled agent event type")
		return nil
	}

	return s.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: acp.SessionId(sessionID),
		Update:    *upd,
		Meta:      meta,
	})
}

// promptBlocksToText flattens ACP content blocks into a simple user text.
func promptBlocksToText(blocks []acp.ContentBlock) string {
	if len(blocks) == 0 {
		return ""
	}

	var parts []string
	for _, b := range blocks {
		if b.Text != nil {
			parts = append(parts, b.Text.Text)
		} else if b.ResourceLink != nil {
			parts = append(parts, b.ResourceLink.Uri)
		} else if b.Resource != nil && b.Resource.Resource.TextResourceContents != nil {
			parts = append(parts, b.Resource.Resource.TextResourceContents.Text)
		}
	}

	return strings.TrimSpace(strings.Join(parts, "\n"))
}
