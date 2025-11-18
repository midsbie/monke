package agent

import (
	"context"

	"github.com/cloudwego/eino/schema"
	"github.com/midsbie/monke/internal/chat"
	"github.com/midsbie/monke/internal/modelclient"
	"github.com/midsbie/monke/internal/types"
)

// ModelGenerator defines the minimal LLM capability needed by Agent.
// Consumers define interfaces, not providers - this keeps contracts minimal
// and prevents coupling to the full ModelClient interface.
// Exported for compile-time checks in provider packages.
type ModelGenerator interface {
	Generate(ctx context.Context, msgs []*schema.Message, tools []*schema.ToolInfo) (*schema.Message, types.TokenUsage, error)
	Stream(ctx context.Context, msgs []*schema.Message, tools []*schema.ToolInfo) (modelclient.StreamReader, error)
}

// TranscriptStore defines the minimal conversation storage needed by Agent.
// Agent only needs Context, Append, and Reset - not the full TranscriptStore interface.
// Exported for compile-time checks in provider packages.
type TranscriptStore interface {
	Context() []*schema.Message
	Append(entries ...*chat.Entry) error
	Reset() error
}
