package client

import (
	"context"
)

// EXPERIMENTAL: TerminalPort is not fully wired; do not use in production.
// All methods return empty/zero values. This port must be properly implemented
// or removed before production use.
type terminalPort struct{}

func newTerminalPort() TerminalPort { return &terminalPort{} }

func (t *terminalPort) Create(ctx context.Context, cols, rows int) (string, error)   { return "", nil }
func (t *terminalPort) Output(ctx context.Context, termID string, data []byte) error { return nil }
func (t *terminalPort) KillCommand(ctx context.Context, termID string) error         { return nil }
func (t *terminalPort) Release(ctx context.Context, termID string) error             { return nil }
func (t *terminalPort) WaitExit(ctx context.Context, termID string) (int, error)     { return 0, nil }
