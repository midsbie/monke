package types

// TokenUsage represents model token consumption.
type TokenUsage struct {
	Input  int `json:"input"`
	Cached int `json:"cached"`
	Output int `json:"output"`
}

func (u *TokenUsage) Add(n *TokenUsage) {
	u.Input += n.Input
	u.Cached += n.Cached
	u.Output += n.Output
}

type MessageCounters struct {
	User, Assistant, Tools int
}

// ContentFormat describes the rendering format of textual content.
// It allows tools and renderers to coordinate on how to present content
// such as plain text vs markdown.
type ContentFormat string

const (
	ContentFormatPlain    ContentFormat = "plain"
	ContentFormatMarkdown ContentFormat = "markdown"
)
