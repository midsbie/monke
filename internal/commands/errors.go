package commands

import "fmt"

// UserError wraps a public-facing message and an internal cause.
// The router will emit the Public message to the UI and suppress details.
type UserError struct {
	Public      string
	Cause       error
	Recoverable bool
}

func (e *UserError) Error() string {
	if e.Cause == nil {
		return e.Public
	}
	if e.Public == "" {
		return e.Cause.Error()
	}
	return fmt.Sprintf("%s: %v", e.Public, e.Cause)
}

func NewUserError(public string, cause error, recoverable bool) *UserError {
	return &UserError{Public: public, Cause: cause, Recoverable: recoverable}
}
