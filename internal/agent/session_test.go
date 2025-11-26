package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/midsbie/monke/internal/workspace"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewSessionContext(t *testing.T) {
	// Create temp directory for workspace
	tmpDir, err := os.MkdirTemp("", "session-test-*")
	require.NoError(t, err)
	defer os.RemoveAll(tmpDir)

	ws, err := workspace.New(tmpDir)
	require.NoError(t, err)

	sc := NewSessionContext(ws)

	// Should have correct workspace root
	assert.Equal(t, filepath.Clean(tmpDir), sc.WorkspaceRoot)

	// Should have runtime OS and Arch
	assert.Equal(t, runtime.GOOS, sc.OS)
	assert.Equal(t, runtime.GOARCH, sc.Arch)
}

func TestSessionContextRender(t *testing.T) {
	sc := &SessionContext{
		WorkspaceRoot: "/test/workspace",
		OS:            "darwin",
		Arch:          "arm64",
	}
	result := sc.Render()

	expected := "<session_context>\n- OS: darwin\n- Arch: arm64\n- Workspace root: /test/workspace\n</session_context>"
	assert.Equal(t, expected, result)
}
