package acp

import (
	"context"
	"fmt"
	"log/slog"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/midsbie/monke/internal/agent"
	"github.com/midsbie/monke/internal/mappings"
	"github.com/midsbie/monke/internal/tools"
)

const (
	optionAllowOnce   = "approve"
	optionAllowAlways = "approve_always"
	optionDenyOnce    = "deny"
)

// rpcAuthorizer implements agent.Authorizer by forwarding requests to
// the ACP client via RequestPermission RPC.
type rpcAuthorizer struct {
	conn acpsdk.Client
	sid  string
	seq  *seqState
}

// rpcAuthorizerFactory constructs per-session rpcAuthorizer instances bound to
// the ACP client and the session's sequencing state.
type rpcAuthorizerFactory struct {
	conn acpsdk.Client
	seq  *seqState
}

func (f *rpcAuthorizerFactory) New(sid string) agent.Authorizer {
	return &rpcAuthorizer{conn: f.conn, sid: sid, seq: f.seq}
}

func (a *rpcAuthorizer) Authorize(ctx context.Context, call *tools.Call) (agent.AuthorizationResult, error) {
	// Wait until all previously assigned events have been transported
	_ = waitTransportBarrier(ctx, a.seq, slog.Default(), "authorize")

	title := call.HumanName()
	permissionText, _ := call.PermissionText()
	req := acpsdk.RequestPermissionRequest{
		SessionId: acpsdk.SessionId(a.sid),
		ToolCall: acpsdk.ToolCallUpdate{
			ToolCallId: acpsdk.ToolCallId(call.ID()),
			Title:      &title,
			Content:    mappings.ACPToolCallTextBlockContent(permissionText),
		},
		Options: []acpsdk.PermissionOption{
			{
				OptionId: optionAllowOnce,
				Name:     "Approve",
				Kind:     acpsdk.PermissionOptionKindAllowOnce,
			},
			{
				OptionId: optionAllowAlways,
				Name:     "Approve and remember",
				Kind:     acpsdk.PermissionOptionKindAllowAlways,
			},
			{
				OptionId: optionDenyOnce,
				Name:     "Deny",
				Kind:     acpsdk.PermissionOptionKindRejectOnce,
			},
		},
	}

	resp, err := a.conn.RequestPermission(ctx, req)
	if err != nil {
		return agent.AuthorizationResult{
			Status: agent.ToolAuthDeniedPrepError,
			Reason: "RPC error",
			Err:    err,
		}, err
	}

	// Map ACP response to agent result
	if resp.Outcome.Selected != nil {
		// User selected an option
		switch resp.Outcome.Selected.OptionId {
		case optionAllowOnce:
			return agent.AuthorizationResult{Status: agent.ToolAuthApproved, Reason: "user approved"}, nil

		case optionAllowAlways:
			return agent.AuthorizationResult{Status: agent.ToolAuthApproved, Reason: "user approved (remember)", Remember: true}, nil

		case optionDenyOnce:
			return agent.AuthorizationResult{
				Status: agent.ToolAuthDeniedByUser,
				Reason: "user denied",
			}, nil

		default:
			return agent.AuthorizationResult{
				Status: agent.ToolAuthDeniedPrepError,
				Reason: fmt.Sprintf("unknown option: %v", resp.Outcome.Selected.OptionId),
			}, fmt.Errorf("unknown permission option")
		}
	} else if resp.Outcome.Cancelled != nil {
		// User cancelled the permission request
		return agent.AuthorizationResult{
			Status: agent.ToolAuthDeniedByUser,
			Reason: "user cancelled",
		}, nil
	}

	// Unknown outcome
	return agent.AuthorizationResult{
		Status: agent.ToolAuthDeniedPrepError,
		Reason: "unknown outcome",
	}, fmt.Errorf("unknown permission outcome")
}
