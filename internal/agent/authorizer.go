package agent

import "context"

// Authorizer defines the interface for tool authorization decisions
type Authorizer interface {
	// Authorize requests permission to execute a tool
	// name: tool name for display
	// preview: human-readable description of what the tool will do
	// internal: true if this is an internal tool that normally auto-approves
	// Returns authorization result or error if authorization cannot be determined
	Authorize(ctx context.Context, name, preview string, internal bool) (AuthorizationResult, error)
}
