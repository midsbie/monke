package types

// StopReason represents the final status of a conversation/turn sequence.
type StopReason int

const (
	StopReasonUnknown StopReason = iota
	StopReasonEndTurn
	StopReasonCancelled
	StopReasonMaxTurnExceeded
)

var stopReasonMap = map[StopReason]string{
	StopReasonEndTurn:         "EndTurn",
	StopReasonCancelled:       "Cancelled",
	StopReasonMaxTurnExceeded: "MaxTurnExceeded",
}

func (s StopReason) String() string {
	if str, ok := stopReasonMap[s]; ok {
		return str
	}

	return "Unknown"
}

func (s StopReason) IsOK() bool    { return s == StopReasonEndTurn }
func (s StopReason) IsError() bool { return s != StopReasonEndTurn }
