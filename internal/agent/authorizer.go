package agent

import (
	"context"

	"github.com/midsbie/monke/internal/tools"
)

// Authorizer defines the interface for tool authorization decisions
type Authorizer interface {
	// Authorize requests permission to execute a tool
	// tools: the tool to authorize
	// preview: human-readable description of what the tool will do
	// Returns authorization result or error if authorization cannot be determined
	Authorize(ctx context.Context, tool tools.ToolProvider, preview string) (AuthorizationResult, error)
}
