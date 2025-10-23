package tools

import (
	"context"

	"github.com/cloudwego/eino/schema"
)

// Call is a bound tool invocation that wraps the resolved provider,
// parsed arguments, and the originating schema.ToolCall.
//
// Responsibilities:
//   - Provide a stable abstraction for preview and execution of a single call
//   - Expose lightweight metadata accessors for logging and events
//   - Keep construction separate (Registry.Bind) to respect SRP
type Call struct {
	provider Provider
	args     *Args
	schema   *schema.ToolCall
}

// newCall constructs a Call. The schema pointer is kept for logging/event needs.
func newCall(provider Provider, args *Args, schema *schema.ToolCall) *Call {
	return &Call{provider: provider, args: args, schema: schema}
}

// Execute runs the tool provider with bound arguments.
func (c *Call) Execute(ctx context.Context) ToolResult {
	return c.provider.Run(ctx, c.args)
}

// Preview returns a dry-run description from the provider.
func (c *Call) Preview(ctx context.Context) (string, error) {
	return c.provider.Preview(ctx, c.args)
}

// Provider returns the underlying ToolProvider.
func (c *Call) Provider() Provider { return c.provider }

// Args returns the parsed tool arguments.
func (c *Call) Args() *Args { return c.args }

// Schema returns the original schema.ToolCall value pointer.
func (c *Call) Schema() *schema.ToolCall { return c.schema }

// ID returns the tool call ID.
func (c *Call) ID() string { return c.schema.ID }

// Name returns the tool function name.
func (c *Call) Name() string { return c.schema.Function.Name }

// HumanName returns the tool function human name.
func (c *Call) HumanName() string { return c.provider.HumanName() }
