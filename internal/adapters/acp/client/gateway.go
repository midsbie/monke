package acpclient

import (
	"context"

	acp "github.com/coder/acp-go-sdk"
	appclient "github.com/midsbie/monke/internal/app/agent/client"
	"github.com/midsbie/monke/internal/logging"
	"github.com/midsbie/monke/internal/mappings"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/pkg/acp/client"
	"github.com/rs/zerolog"
)

var _ appclient.Upstream = (*Gateway)(nil)

// Gateway translates application-layer upstream calls to ACP wire protocol.
// It implements the appclient.Upstream interface and serves as the boundary
// between the transport-agnostic application layer and ACP-specific transport.
type Gateway struct {
	id string
	tr client.Transport
}

// NewGateway constructs a Gateway for the given session ID and transport.
func NewGateway(id string, tr client.Transport) *Gateway {
	return &Gateway{id: id, tr: tr}
}

// SendPrompt translates app-native blocks to ACP PromptRequest and returns app-native StopCode.
func (g *Gateway) SendPrompt(ctx context.Context, blocks []appclient.Block) (types.StopReason, error) {
	logger := logging.Sub("Gateway.SendPrompt",
		func(l zerolog.Context) zerolog.Context { return l.Str("session_id", g.id) })

	acpBlocks := make([]acp.ContentBlock, 0, len(blocks))
	for _, b := range blocks {
		switch block := b.(type) {
		case appclient.TextBlock:
			acpBlocks = append(acpBlocks, acp.TextBlock(block.Text))
		case appclient.ResourceLinkBlock:
			// ResourceLinkBlock requires name and URI; use URI for both if name is empty
			name := block.URI // Could be enhanced to extract name from URI
			acpBlocks = append(acpBlocks, acp.ResourceLinkBlock(name, block.URI))
		}
	}

	req := acp.PromptRequest{
		SessionId: acp.SessionId(g.id),
		Prompt:    acpBlocks,
	}

	logger.Info().Int("num_blocks", len(acpBlocks)).Msg("Sending prompt to ACP server")
	resp, err := g.tr.Prompt(ctx, req)
	if err != nil {
		logger.Error().Err(err).Msg("Prompt request failed")
		return types.StopReasonUnknown, err
	}

	logger.Info().Interface("response", resp).
		Str("stop_reason", string(resp.StopReason)).Msg("Prompt completed")

	return mappings.ACPToStopReason(resp.StopReason), nil
}

// Cancel sends a cancellation request for the given session.
func (g *Gateway) Cancel(ctx context.Context) error {
	return g.tr.Cancel(ctx, acp.CancelNotification{
		SessionId: acp.SessionId(g.id),
	})
}

// SetMode sets the session mode.
func (g *Gateway) SetMode(ctx context.Context, mode string) error {
	_, err := g.tr.SetSessionMode(ctx, acp.SetSessionModeRequest{
		SessionId: acp.SessionId(g.id),
		ModeId:    acp.SessionModeId(mode),
	})
	return err
}

// SetModel sets the session model.
func (g *Gateway) SetModel(ctx context.Context, model string) error {
	_, err := g.tr.SetSessionModel(ctx, acp.SetSessionModelRequest{
		SessionId: acp.SessionId(g.id),
		ModelId:   acp.ModelId(model),
	})
	return err
}
