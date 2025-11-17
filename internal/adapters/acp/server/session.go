package acp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	acp "github.com/coder/acp-go-sdk"
	acperrors "github.com/midsbie/monke/internal/adapters/acp/errors"
	"github.com/midsbie/monke/internal/app/agent"
	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/logging"
	"github.com/midsbie/monke/internal/mappings"
	"github.com/midsbie/monke/pkg/acp/server"
)

var (
	_ server.ACPSession = (*SessionAdapter)(nil)

	// ErrUnimplemented indicates that the requested operation is not yet implemented.
	ErrUnimplemented = errors.New("not implemented")
)

// Sequencer manages sequence number assignment and transport tracking.
type Sequencer interface {
	Next() uint64
	LastAssigned() uint64
	MarkTransported(seq uint64)
	WaitTransported(ctx context.Context, target uint64, opts ...WaitOpt) bool
}

// SessionAdapter implements the server.ACPSession interface and adapts a
// transport-agnostic core session to the ACP protocol.
type SessionAdapter struct {
	sess agent.ServerSession
	conn acp.Client
	seq  Sequencer
}

func NewSessionAdapter(sess agent.ServerSession, conn acp.Client, seq Sequencer) *SessionAdapter {
	return &SessionAdapter{
		sess: sess,
		conn: conn,
		seq:  seq,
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
	turn, err := s.sess.StartTurn(userText)
	if err != nil {
		return acp.PromptResponse{}, fmt.Errorf("failed to start turn: %w", err)
	}

	logger := logging.Sub("acp.server.SessionAdapter.Prompt", slog.String("session_id", s.sess.ID()))
	logger.Info("Turn beginning")
eventloop:
	for {
		select {
		case <-ctx.Done():
			logger.Debug("Context done")
			turn.Cancel()
			break eventloop

		case ev, ok := <-turn.Events():
			if !ok {
				logger.Debug("Turn event channel closed")
				break eventloop
			}

			logger.Debug("Received agent event", "event", ev)

			// Handle the event by sending an ACP update, continuing to process other
			// events even if handling fails.
			if err := s.handleEvent(ctx, string(params.SessionId), ev); err != nil {
				logger.Error("Failed to handle agent event", "error", err)
			}
		}
	}

	logger.Debug("Turn ending")
	res := turn.Wait()
	// Ensure all previously assigned events have been transported before returning
	_ = waitTransportBarrier(ctx, s.seq, logger, "prompt")

	meta := acperrors.ErrorToMeta(res.Err)
	ar := acp.PromptResponse{StopReason: mappings.StopReasonToACP(res.StopReason), Meta: meta}
	logger.Debug("Turn ended", "response", ar)
	return ar, nil
}

func (s *SessionAdapter) SetMode(ctx context.Context, params acp.SetSessionModeRequest) error {
	return ErrUnimplemented
}

func (s *SessionAdapter) SetModel(ctx context.Context, params acp.SetSessionModelRequest) error {
	return ErrUnimplemented
}

func (s *SessionAdapter) handleEvent(ctx context.Context, sessionID string, ev events.Event) error {
	var (
		t   events.Transportable
		seq uint64
	)
	if se, ok := ev.(events.Sequenced); ok {
		t = se.T
		seq = se.Seq
	} else if tr, ok := ev.(events.Transportable); ok {
		t = tr
		slog.Warn("Transportable event received lacking sequence", "event", ev)
	} else {
		// Non-transportable events are intentionally ignored
		return nil
	}

	upd, meta := mappings.EventToACPUpdate(t)
	if upd == nil {
		slog.Warn("Unhandled agent event type", "event", ev)
		return nil
	}

	err := s.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: acp.SessionId(sessionID),
		Update:    *upd,
		Meta:      meta,
	})
	if err == nil && seq > 0 {
		slog.Debug("session.update.transported", "seq", seq)
		s.seq.MarkTransported(seq)
	}
	return err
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
