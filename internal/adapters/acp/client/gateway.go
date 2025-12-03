package acpclient

import (
	"context"
	"log/slog"

	acp "github.com/coder/acp-go-sdk"
	acperrors "github.com/midsbie/monke/internal/adapters/acp/errors"
	appclient "github.com/midsbie/monke/internal/app/agent/client"
	"github.com/midsbie/monke/internal/logging"
	"github.com/midsbie/monke/internal/mappings"
	"github.com/midsbie/monke/internal/types"
	"github.com/midsbie/monke/pkg/acp/client"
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
	logger := logging.Sub("Gateway.SendPrompt", slog.String("session_id", g.id))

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

	logger.Info("Sending prompt to ACP server", "num_blocks", len(acpBlocks))
	resp, err := g.tr.Prompt(ctx, req)
	if err != nil {
		logger.Error("Prompt request failed",
			"error", err,
			"ctx_err", ctx.Err())
		return types.StopReasonNone, err
	}

	logger.Info("Prompt completed",
		"response", resp,
		"stop_reason", string(resp.StopReason))

	// Extract error from metadata if present
	if errDTO := acperrors.ExtractFromMeta(resp.Meta); errDTO != nil {
		logger.Debug("Prompt response meta contained error DTO",
			"code", errDTO.Code,
			"source", errDTO.Source,
			"summary", errDTO.Summary,
			"stop_reason_from_acp", string(resp.StopReason))
		return types.StopReasonError, errDTO
	}

	// Convert Meta to map[string]any for stop reason parsing
	var metaMap map[string]any
	if m, ok := resp.Meta.(map[string]any); ok {
		metaMap = m
	}

	sr := mappings.ACPToStopReason(resp.StopReason, metaMap)
	logger.Debug("Mapped ACP stop reason to client stop reason",
		"acp_stop_reason", resp.StopReason,
		"client_stop_reason", sr)
	return sr, nil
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
