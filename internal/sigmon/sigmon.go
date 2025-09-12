package sigmon

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

type InterruptEvent int

const (
	// FirstInterrupt indicates the first user interrupt in the current window.
	FirstInterrupt InterruptEvent = iota + 1
	// Terminate indicates a subsequent interrupt that should terminate.
	Terminate
)

type SignalMonitor struct {
	sigs  []os.Signal
	mu    sync.Mutex
	armed bool // false => next interrupt is FirstInterrupt; true => next is Terminate
}

// NewSignalMonitor subscribes to SIGINT/SIGTERM by default.
func NewSignalMonitor(sigs ...os.Signal) *SignalMonitor {
	if len(sigs) == 0 {
		sigs = []os.Signal{syscall.SIGINT, syscall.SIGTERM}
	}
	return &SignalMonitor{sigs: sigs}
}

// Run starts monitoring. It sends InterruptEvent values until ctx is done, then closes the channel.
// Policy: first interrupt => FirstInterrupt; next => Terminate.
// The policy can be reset by calling Reset().
func (m *SignalMonitor) Run(ctx context.Context) <-chan InterruptEvent {
	out := make(chan InterruptEvent, 1)

	// Go only guarantees delivery if there’s room in the channel. Buffer size of 2 is so we
	// don’t drop a rapid second ^C before the first is handled, which is super unlikely to
	// happen anyway.
	c := make(chan os.Signal, 2)
	signal.Notify(c, m.sigs...)

	go func() {
		defer func() {
			signal.Stop(c)
			close(out)
		}()
		for {
			select {
			case <-ctx.Done():
				return
			case <-c:
				m.mu.Lock()
				if !m.armed {
					m.armed = true
					m.mu.Unlock()
					out <- FirstInterrupt
					continue
				}

				m.mu.Unlock()
				out <- Terminate
			}
		}
	}()

	return out
}

// Reset arms the policy so the next interrupt is again treated as FirstInterrupt.
// Your app can call this whenever it’s appropriate (e.g., at the start of a new prompt).
func (m *SignalMonitor) Reset() {
	m.mu.Lock()
	m.armed = false
	m.mu.Unlock()
}
