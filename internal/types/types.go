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
