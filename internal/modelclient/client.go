package modelclient

import (
	"context"
	"maps"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/types"
	"log/slog"
)

const defaultTimeout = 180 * time.Second

// StreamReader wraps eino's stream reader with our domain types.
type StreamReader interface {
	// Recv reads the next chunk. Returns io.EOF when stream is complete.
	Recv() (*schema.Message, error)

	// Close releases resources. Should be called even on error.
	Close() error
}

// ModelClient provides a simplified interface for model interaction.
// This interface is kept for internal factory use within this package.
// Consumers (like agent) define their own minimal interfaces instead.
type ModelClient interface {
	Generate(ctx context.Context, messages []*schema.Message, tools []*schema.ToolInfo) (*schema.Message, types.TokenUsage, error)
	Stream(ctx context.Context, messages []*schema.Message, tools []*schema.ToolInfo) (StreamReader, error)
}

// client implements ModelClient using Eino's ToolCallingChatModel
var _ ModelClient = (*client)(nil)

type client struct {
	chatModel model.ToolCallingChatModel
	timeout   time.Duration
}

// NewClient creates a new model client with the provided chat model
func NewClient(chatModel model.ToolCallingChatModel) *client {
	return &client{
		chatModel: chatModel,
		// TODO: make this configurable
		timeout: defaultTimeout,
	}
}

// Generate sends a request to the model and returns the response with usage stats
func (c *client) Generate(ctx context.Context, messages []*schema.Message, tools []*schema.ToolInfo) (*schema.Message, types.TokenUsage, error) {
	genCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	var opts []model.Option
	if len(tools) > 0 {
		opts = append(opts, model.WithTools(tools), model.WithToolChoice(schema.ToolChoiceAllowed))
	}

	resp, err := c.chatModel.Generate(genCtx, messages, opts...)
	if err != nil {
		return nil, types.TokenUsage{}, err
	}

	// Extract usage information
	usage := types.TokenUsage{
		Input:  resp.ResponseMeta.Usage.PromptTokens,
		Cached: resp.ResponseMeta.Usage.PromptTokenDetails.CachedTokens,
		Output: resp.ResponseMeta.Usage.CompletionTokens,
	}

	return resp, usage, nil
}

// streamReader implements StreamReader by wrapping eino's stream reader.
type streamReader struct {
	reader *schema.StreamReader[*schema.Message]
	cancel context.CancelFunc
}

func (s *streamReader) Recv() (*schema.Message, error) {
	return s.reader.Recv()
}

func (s *streamReader) Close() error {
	s.cancel()
	s.reader.Close()
	return nil
}

// Stream sends a streaming request to the model and returns a reader for chunks.
func (c *client) Stream(ctx context.Context, messages []*schema.Message, tools []*schema.ToolInfo) (StreamReader, error) {
	streamCtx, cancel := context.WithTimeout(ctx, c.timeout)

	var opts []model.Option
	if len(tools) > 0 {
		opts = append(opts, model.WithTools(tools), model.WithToolChoice(schema.ToolChoiceAllowed))
	}

	reader, err := c.chatModel.Stream(streamCtx, messages, opts...)
	if err != nil {
		cancel()

		attrs := []slog.Attr{
			slog.Any("error", err),
			slog.Int("message_count", len(messages)),
			slog.Int("tool_count", len(tools)),
			slog.Duration("timeout", c.timeout),
			slog.Bool("timeout_exceeded", streamCtx.Err() == context.DeadlineExceeded),
		}

		slog.LogAttrs(context.Background(), slog.LevelError, "Model stream failed", attrs...)
		return nil, err
	}

	return &streamReader{
		reader: reader,
		cancel: cancel,
	}, nil
}

// ToolCallAccumulator accumulates streaming tool call fragments by index.
type ToolCallAccumulator struct {
	calls map[int]*schema.ToolCall
}

// NewToolCallAccumulator creates a new accumulator.
func NewToolCallAccumulator() *ToolCallAccumulator {
	return &ToolCallAccumulator{
		calls: make(map[int]*schema.ToolCall),
	}
}

// Accumulate merges tool calls from a chunk into the accumulator.
// Tool calls are keyed by their Index field (or position if Index is nil).
// For each tool call, Arguments are concatenated and other fields use the first non-empty value.
func (a *ToolCallAccumulator) Accumulate(toolCalls []schema.ToolCall) {
	for _, tc := range toolCalls {
		idx := len(a.calls) // default to next position
		if tc.Index != nil {
			idx = *tc.Index
		}

		existing, found := a.calls[idx]
		if !found {
			// New tool call, add it
			tcCopy := tc
			a.calls[idx] = &tcCopy
			continue
		}

		// Merge into existing tool call
		if existing.ID == "" && tc.ID != "" {
			existing.ID = tc.ID
		}
		if existing.Type == "" && tc.Type != "" {
			existing.Type = tc.Type
		}
		if existing.Function.Name == "" && tc.Function.Name != "" {
			existing.Function.Name = tc.Function.Name
		}

		// Always accumulate arguments (they come in fragments)
		existing.Function.Arguments += tc.Function.Arguments

		// Merge extra fields if present
		if len(tc.Extra) > 0 {
			if existing.Extra == nil {
				existing.Extra = make(map[string]any)
			}
			maps.Copy(existing.Extra, tc.Extra)
		}
	}
}

// ToArray converts the accumulated tool calls to an array.
// Returns nil if no tool calls have been accumulated.
func (a *ToolCallAccumulator) ToArray() []schema.ToolCall {
	if len(a.calls) == 0 {
		return nil
	}

	result := make([]schema.ToolCall, len(a.calls))
	for idx, tc := range a.calls {
		result[idx] = *tc
	}
	return result
}

// TextFromMessage extracts text content from a message
func TextFromMessage(msg *schema.Message) string {
	if msg == nil {
		return ""
	}

	if len(msg.MultiContent) < 1 {
		return msg.Content
	}

	var textParts []string
	for _, part := range msg.MultiContent {
		switch part.Type {
		case schema.ChatMessagePartTypeText:
			if part.Text == "" {
				slog.Warn("Text part with empty text", "part", part)
				continue
			}
			textParts = append(textParts, part.Text)
		default:
			slog.Warn("Unsupported message part type", "part", part)
		}
	}

	return strings.TrimSpace(strings.Join(textParts, " "))
}
