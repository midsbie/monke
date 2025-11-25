package agent

import "fmt"

// SessionContext holds environment information for a conversation session.
// It is rendered once at the start of a conversation to provide the agent
// with contextual information about the workspace.
type SessionContext struct {
	WorkspaceRoot string
}

// Render returns the session context formatted as XML-wrapped content.
// XML tags are used per Anthropic's recommendations for structured prompts.
func (sc *SessionContext) Render() string {
	return fmt.Sprintf("<session_context>\n- Workspace root: %s\n</session_context>",
		sc.WorkspaceRoot)
}
