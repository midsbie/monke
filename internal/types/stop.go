package types

// StopReason represents the final status of a conversation/turn sequence.
type StopReason int

const (
	StopReasonUnknown StopReason = iota
	StopReasonEndTurn
	StopReasonCancelled
	StopReasonMaxTurnExceeded
)

func (s StopReason) IsOK() bool    { return s == StopReasonEndTurn }
func (s StopReason) IsError() bool { return s != StopReasonEndTurn }
