package transcript

// TerminationStatus is an enum for session termination reasons as presented to the UI
type TerminationStatus string

const (
	TerminationOK        TerminationStatus = "ok"
	TerminationMaxRounds TerminationStatus = "tool_execution_exceeded"
	TerminationCancelled TerminationStatus = "cancelled"
)

// MapTerminationToStatusKind provides a canonical mapping from a
// TerminationStatus (session-level outcome) to a StatusKind used by the read model.
// Defaults to StatusDone for unknown values to remain forward compatible.
func MapTerminationToStatusKind(t TerminationStatus) StatusKind {
	switch t {
	case TerminationOK:
		return StatusDone
	case TerminationMaxRounds:
		return StatusAgentStoppedMaxRounds
	case TerminationCancelled:
		return StatusCancelled
	default:
		return StatusDone
	}
}
