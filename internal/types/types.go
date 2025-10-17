package types

// TokenUsage represents model token consumption.
type TokenUsage struct {
	Input, Cached, Output int
}

type MessageCounters struct {
	User, Assistant, Tools int
}
