package agent

import (
	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/types"
)

// ResponseAccumulator accumulates streaming chunks into a complete response.
type ResponseAccumulator struct {
	resp      *schema.Message
	toolCalls *modelclient.ToolCallAccumulator
	usage     types.TokenUsage
}

// NewResponseAccumulator creates a new accumulator.
func NewResponseAccumulator() *ResponseAccumulator {
	return &ResponseAccumulator{
		toolCalls: modelclient.NewToolCallAccumulator(),
	}
}

// Add incorporates a chunk into the accumulated response.
// Returns the chunk's usage (may be zero).
func (a *ResponseAccumulator) Add(chunk *schema.Message) types.TokenUsage {
	var usage types.TokenUsage

	// Accumulate content
	if a.resp == nil {
		a.resp = chunk
	} else {
		a.resp.Content += chunk.Content
		if len(chunk.MultiContent) > 0 {
			a.resp.MultiContent = append(a.resp.MultiContent, chunk.MultiContent...)
		}
	}

	// Accumulate tool calls
	a.toolCalls.Accumulate(chunk.ToolCalls)

	// Extract usage
	if chunk.ResponseMeta != nil {
		a.resp.ResponseMeta = chunk.ResponseMeta
		if chunk.ResponseMeta.Usage != nil {
			usage = types.TokenUsage{
				Input:  chunk.ResponseMeta.Usage.PromptTokens,
				Cached: chunk.ResponseMeta.Usage.PromptTokenDetails.CachedTokens,
				Output: chunk.ResponseMeta.Usage.CompletionTokens,
			}
			a.usage.Add(&usage)
		}
	}

	return usage
}

// Result returns the accumulated response with tool calls attached.
// Returns nil if no chunks were added.
func (a *ResponseAccumulator) Result() *schema.Message {
	if a.resp == nil {
		return nil
	}

	a.resp.ToolCalls = a.toolCalls.ToArray()
	return a.resp
}

// Usage returns the total accumulated usage.
func (a *ResponseAccumulator) Usage() types.TokenUsage {
	return a.usage
}
