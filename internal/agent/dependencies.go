package agent

import (
	"context"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/chat"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/internal/types"
)

// ModelGenerator defines the minimal LLM capability needed by Agent.
// Consumers define interfaces, not providers - this keeps contracts minimal
// and prevents coupling to the full ModelClient interface.
// Exported for compile-time checks in provider packages.
type ModelGenerator interface {
	Generate(ctx context.Context, msgs []*schema.Message, tools []*schema.ToolInfo) (*schema.Message, types.TokenUsage, error)
}

// TranscriptStore defines the minimal conversation storage needed by Agent.
// Agent only needs Context, Append, and Reset - not the full TranscriptStore interface.
// Exported for compile-time checks in provider packages.
type TranscriptStore interface {
	Context() []*schema.Message
	Append(msgs ...*chat.Message) error
	Reset() error
}

// ToolPreviewer defines the minimal tool preview capability needed for authorization.
// Agent doesn't need the full ToolProvider interface - just name and preview.
// Exported for compile-time checks in provider packages.
type ToolPreviewer interface {
	Name() string
	Preview(ctx context.Context, args tools.Args) (string, error)
}
