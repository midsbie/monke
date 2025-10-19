package types

// StopReason represents the final status of a conversation/turn sequence.
type StopReason int

const (
	StopReasonUnknown StopReason = iota
	StopReasonEndTurn
	StopReasonMaxTurnExceeded
	StopReasonCancelled
	StopReasonError
)

var stopReasonToString = map[StopReason]string{
	StopReasonUnknown:         "Unknown",
	StopReasonEndTurn:         "EndTurn",
	StopReasonMaxTurnExceeded: "MaxTurnExceeded",
	StopReasonCancelled:       "Cancelled",
	StopReasonError:           "Error",
}

func (s StopReason) String() string {
	if str, ok := stopReasonToString[s]; ok {
		return str
	}

	return "Unknown"
}

func (s StopReason) IsOK() bool    { return s == StopReasonEndTurn }
func (s StopReason) IsError() bool { return s != StopReasonEndTurn }
