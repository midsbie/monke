package acp

import (
	"context"
	"fmt"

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
}

// rpcAuthorizerFactory constructs per-session rpcAuthorizer instances bound to
// the ACP client and the session's sequencing state.
type rpcAuthorizerFactory struct {
	conn acpsdk.Client
}

func (f *rpcAuthorizerFactory) New(sid string) agent.Authorizer {
	return &rpcAuthorizer{conn: f.conn, sid: sid}
}

func (a *rpcAuthorizer) Authorize(ctx context.Context, call *tools.Call) (agent.AuthorizationResult, error) {
	title := call.HumanName()
	preview := ""
	var desc *tools.ToolDescription

	if d, err := call.Description(); err == nil && d != nil {
		desc = d
		if desc.Title != "" {
			title = desc.Title
		}
		preview = desc.Preview
	}

	toolCall := acpsdk.RequestPermissionToolCall{
		ToolCallId: acpsdk.ToolCallId(call.ID()),
		Title:      &title,
		Content:    mappings.ACPToolCallTextBlockContent(preview),
	}
	if desc != nil {
		if kind := mappings.ACPToolKindFromType(desc.Kind); kind != nil {
			toolCall.Kind = kind
		}
		if locs := mappings.ACPToolLocationsFromType(desc.Locations); len(locs) > 0 {
			toolCall.Locations = locs
		}
	}

	req := acpsdk.RequestPermissionRequest{
		SessionId: acpsdk.SessionId(a.sid),
		ToolCall:  toolCall,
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
			Err:    err,
		}, err
	}

	// Map ACP response to agent result
	if resp.Outcome.Selected != nil {
		// User selected an option
		switch resp.Outcome.Selected.OptionId {
		case optionAllowOnce:
			return agent.AuthorizationResult{
				Status: agent.ToolAuthApproved,
				Source: agent.AuthSourceUser,
			}, nil

		case optionAllowAlways:
			return agent.AuthorizationResult{
				Status:   agent.ToolAuthApproved,
				Remember: true,
				Source:   agent.AuthSourceUser,
			}, nil

		case optionDenyOnce:
			return agent.AuthorizationResult{
				Status: agent.ToolAuthDeniedByUser,
				Source: agent.AuthSourceUser,
			}, nil

		default:
			return agent.AuthorizationResult{
				Status: agent.ToolAuthDeniedPrepError,
				Source: agent.AuthSourceUser,
			}, fmt.Errorf("unknown permission option")
		}
	} else if resp.Outcome.Cancelled != nil {
		// User cancelled the permission request
		return agent.AuthorizationResult{
			Status: agent.ToolAuthDeniedByUser,
			Source: agent.AuthSourceUser,
		}, nil
	}

	// Unknown outcome
	return agent.AuthorizationResult{
		Status: agent.ToolAuthDeniedPrepError,
		Source: agent.AuthSourceUser,
	}, fmt.Errorf("unknown permission outcome")
}
