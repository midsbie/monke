package tools

import (
	"context"
	"fmt"
	"sync"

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

	execCtx *ExecutionContext

	// memoized description
	descOnce sync.Once
	desc     *ToolDescription
	descErr  error
}

// newCall constructs a Call. The schema pointer is kept for logging/event needs.
func newCall(provider Provider, args *Args, schema *schema.ToolCall) *Call {
	return &Call{provider: provider, args: args, schema: schema}
}

// WithExecutionContext attaches an ExecutionContext to the call and returns it.
// The context is optional and only used when the underlying provider supports it.
func (c *Call) WithExecutionContext(execCtx *ExecutionContext) *Call {
	c.execCtx = execCtx
	return c
}

// Execute runs the tool provider with bound arguments.
// When the provider implements ContextualProvider and an ExecutionContext is
// attached, Execute will invoke RunWithContext; otherwise it falls back to Run.
func (c *Call) Execute(ctx context.Context) ToolResult {
	if cp, ok := c.provider.(ContextualProvider); ok && c.execCtx != nil {
		return cp.RunWithContext(ctx, c.args, c.execCtx)
	}
	return c.provider.Run(ctx, c.args)
}

// Description returns a structured, user-facing description of the tool call
// suitable for authorization prompts, logging and protocol mappings. It is
// memoized per Call to avoid recomputing previews.
func (c *Call) Description() (*ToolDescription, error) {
	c.descOnce.Do(func() {
		c.desc, c.descErr = c.provider.Describe(c.args)
		if c.descErr == nil && c.desc == nil {
			c.descErr = fmt.Errorf("provider %T returned nil description", c.provider)
		}
	})
	return c.desc, c.descErr
}

// SubjectVariant returns the subject variant when the provider implements
// SubjectProvider; otherwise ok=false.
func (c *Call) SubjectVariant() (string, bool) {
	if sp, ok := c.provider.(SubjectProvider); ok {
		return sp.SubjectVariant(c.args)
	}
	return "", false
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
