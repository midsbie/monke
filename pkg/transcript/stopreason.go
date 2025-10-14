package transcript

// StopReason represents why a session or turn ended.
type StopReason int

const (
	StopReasonUnknown StopReason = iota
	StopReasonEndTurn
	StopReasonCancelled
	StopReasonMaxTurns
)
