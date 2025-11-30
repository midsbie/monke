package sessionruntime

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	acp "github.com/coder/acp-go-sdk"
	clientadapter "github.com/midsbie/monke/internal/adapters/acp/client"
	appclient "github.com/midsbie/monke/internal/app/agent/client"
	"github.com/midsbie/monke/internal/workspace"
	"github.com/midsbie/monke/pkg/concurrency"
)

// Daemon abstracts the embedded daemon lifecycle. It is deliberately small so that runtime only
// depends on the minimal surface required to manage sessions.
type Daemon interface {
	Run() error
	Wait()
}

// DaemonFactory creates a new daemon instance wired to the given IO streams.
type DaemonFactory func(ctx context.Context, in io.Reader, out io.Writer) (Daemon, error)

// ClientFactory creates a new application client connection over the given IO streams and
// workspace.
type ClientFactory func(ctx context.Context, in io.Writer, out io.Reader, ws *workspace.Workspace) (*clientadapter.ClientConnection, error)

// Runtime owns the embedded daemon, ACP client connection, and the current application session. It
// is responsible for creating and tearing down sessions.
type Runtime struct {
	daemon Daemon
	conn   *clientadapter.ClientConnection

	clientIn  *io.PipeReader
	clientOut *io.PipeWriter

	ws *workspace.Workspace

	mu      sync.RWMutex
	session appclient.ClientSession

	closeOnce sync.Once
}

// NewRuntime constructs a Runtime by wiring an embedded daemon and ACP client connection together
// over in-memory pipes.
func NewRuntime(
	ctx context.Context,
	ws *workspace.Workspace,
	newDaemon DaemonFactory,
	newClient ClientFactory,
) (*Runtime, error) {
	serverIn, clientOut := io.Pipe()
	clientIn, serverOut := io.Pipe()

	cleanup := func() {
		_ = clientIn.Close()
		_ = clientOut.Close()
	}

	d, err := newDaemon(ctx, serverIn, serverOut)
	if err != nil {
		cleanup()
		return nil, err
	}

	go func() {
		if err := d.Run(); err != nil {
			slog.Error("Embedded daemon exited with error", "error", err)
		}
	}()

	c, err := newClient(ctx, clientOut, clientIn, ws)
	if err != nil {
		cleanup()
		return nil, err
	}

	return &Runtime{
		daemon:    d,
		conn:      c,
		clientIn:  clientIn,
		clientOut: clientOut,
		ws:        ws,
	}, nil
}

// Close releases all underlying resources: the current session, client connection, pipes, and
// daemon.
func (rt *Runtime) Close() {
	rt.closeOnce.Do(func() {
		rt.mu.Lock()
		sess := rt.session
		rt.session = nil
		rt.mu.Unlock()

		if sess != nil {
			_ = sess.Close()
		}

		if rt.conn != nil {
			_ = rt.conn.Close()
		}

		if rt.clientOut != nil {
			_ = rt.clientOut.Close()
		}
		if rt.clientIn != nil {
			_ = rt.clientIn.Close()
		}

		if rt.daemon != nil {
			if !concurrency.RunDeadline(time.Second, func() { rt.daemon.Wait() }) {
				slog.Warn("Embedded daemon did not exit in time")
			}
		}
	})
}

// CurrentSession returns the active session, if any.
func (rt *Runtime) CurrentSession() appclient.ClientSession {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return rt.session
}

// NewSession closes any existing session and creates a fresh one. Callers are responsible for
// wiring the session to any UI or transcript models.
func (rt *Runtime) NewSession(ctx context.Context) (appclient.ClientSession, error) {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	if rt.conn == nil {
		return nil, fmt.Errorf("runtime client connection is not initialized")
	}

	if rt.session != nil {
		_ = rt.session.Close()
		rt.session = nil
	}

	sess, err := rt.conn.NewSession(ctx, acp.NewSessionRequest{
		Cwd:        rt.ws.Root().Abs(),
		McpServers: []acp.McpServer{},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create session: %w", err)
	}

	logger := slog.With("session.id", sess.ID(), "workspace.cwd", rt.ws.Root().Abs())
	logger.Info("Client session started")

	rt.session = sess
	return sess, nil
}

// Workspace returns the workspace associated with this runtime.
func (rt *Runtime) Workspace() *workspace.Workspace {
	return rt.ws
}
