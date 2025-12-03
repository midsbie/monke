package types

// StopReason represents the final status of a conversation/turn sequence.
type StopReason int

const (
	StopReasonNone StopReason = iota
	StopReasonEndTurn
	StopReasonMaxTurnExceeded
	StopReasonCancelled
	StopReasonToolDenied
	StopReasonError
)

var stopReasonToString = map[StopReason]string{
	StopReasonNone:            "None",
	StopReasonEndTurn:         "EndTurn",
	StopReasonMaxTurnExceeded: "MaxTurnExceeded",
	StopReasonCancelled:       "Cancelled",
	StopReasonToolDenied:      "ToolDenied",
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
