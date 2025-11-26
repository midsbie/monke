package agent

import (
	"fmt"
	"runtime"

	"github.com/midsbie/monke/internal/workspace"
)

// SessionContext holds environment information for a conversation session.
// It is rendered once at the start of a conversation to provide the agent
// with contextual information about the workspace.
type SessionContext struct {
	WorkspaceRoot string
	OS            string
	Arch          string
}

// NewSessionContext creates a SessionContext by gathering environment information
// from the provided workspace and runtime.
func NewSessionContext(ws *workspace.Workspace) *SessionContext {
	return &SessionContext{
		WorkspaceRoot: ws.Root().Abs(),
		OS:            runtime.GOOS,
		Arch:          runtime.GOARCH,
	}
}

// Render returns the session context formatted as XML-wrapped content.
// XML tags are used per Anthropic's recommendations for structured prompts.
func (sc *SessionContext) Render() string {
	return fmt.Sprintf("<session_context>\n- OS: %s\n- Arch: %s\n- Workspace root: %s\n</session_context>",
		sc.OS, sc.Arch, sc.WorkspaceRoot)
}
