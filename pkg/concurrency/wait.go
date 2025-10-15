package concurrency

import (
	"time"
)

func RunDeadline(timeout time.Duration, pred func()) bool {
	done := make(chan struct{})
	go func() {
		defer func() { _ = recover() }() // isolate caller panic from supervisor

		pred()
		close(done)
	}()

	t := time.NewTimer(timeout)
	defer t.Stop()

	select {
	case <-done:
		return true
	case <-t.C:
		return false
	}
}
