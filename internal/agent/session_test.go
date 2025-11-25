package agent

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSessionContextRender(t *testing.T) {
	sc := &SessionContext{WorkspaceRoot: "/home/user/project"}
	result := sc.Render()

	assert.Contains(t, result, "<session_context>")
	assert.Contains(t, result, "</session_context>")
	assert.Contains(t, result, "/home/user/project")
	assert.Contains(t, result, "Workspace root:")

	// Verify XML structure
	assert.True(t, strings.HasPrefix(result, "<session_context>"))
	assert.True(t, strings.HasSuffix(result, "</session_context>"))
}

func TestSessionContextRenderFormat(t *testing.T) {
	sc := &SessionContext{WorkspaceRoot: "/test/workspace"}
	result := sc.Render()

	expected := "<session_context>\n- Workspace root: /test/workspace\n</session_context>"
	assert.Equal(t, expected, result)
}
