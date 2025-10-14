package fs

import (
	"context"
	"os"

	appclient "github.com/midsbie/monke/internal/app/agent/client"
	"github.com/midsbie/monke/internal/workspace"
)

// WorkspaceFS provides workspace-guarded filesystem access implementing clientdomain.FS.
type WorkspaceFS struct{ ws *workspace.Workspace }

func NewWorkspaceFS(ws *workspace.Workspace) appclient.FS { return &WorkspaceFS{ws: ws} }

func (f *WorkspaceFS) Read(ctx context.Context, path string) ([]byte, error) {
	p, err := f.ws.Resolve(path)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p.Abs())
	if err != nil {
		return nil, err
	}
	_ = ctx // reserved for future use
	return b, nil
}

func (f *WorkspaceFS) Write(ctx context.Context, path string, data []byte) error {
	p, err := f.ws.Resolve(path)
	if err != nil {
		return err
	}
	if err := f.ws.MkdirParents(p); err != nil {
		return err
	}
	_ = ctx // reserved for future use
	return os.WriteFile(p.Abs(), data, 0644)
}
