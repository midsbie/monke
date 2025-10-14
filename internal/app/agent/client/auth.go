package client

// EXPERIMENTAL: AuthPort is not fully wired; do not use in production.
// Begin returns an immediately-closed channel and Respond always returns false.
// This port must be properly implemented or removed before production use.
type authPort struct{}

func newAuthPort() AuthPort { return &authPort{} }

func (a *authPort) Begin(callID, name, preview string) (<-chan bool, func()) {
	ch := make(chan bool)
	cancel := func() { close(ch) }
	return ch, cancel
}

func (a *authPort) Respond(callID string, allow bool) bool {
	return false
}
