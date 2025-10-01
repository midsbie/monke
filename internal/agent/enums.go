package agent

// Status represents the final status of a conversation
type Status int

const (
	StatusOK Status = iota
	StatusToolExecutionExceeded
)

// String returns the string representation of the status
func (s Status) String() string {
	switch s {
	case StatusOK:
		return "ok"
	case StatusToolExecutionExceeded:
		return "max_rounds_exceeded"
	default:
		return "unknown"
	}
}

// IsOK returns true if the status indicates successful completion
func (s Status) IsOK() bool {
	return s == StatusOK
}

// IsError returns true if the status indicates an error condition
func (s Status) IsError() bool {
	return s != StatusOK
}
