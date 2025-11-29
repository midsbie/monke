package commands

import (
	"context"
	"fmt"
	"testing"

	"github.com/midsbie/monke/internal/events"
	"github.com/midsbie/monke/internal/prompts"
	"github.com/midsbie/monke/internal/workspace"
)

type mockBus struct {
	published []events.Event
}

func (m *mockBus) Publish(ev events.Event) error {
	m.published = append(m.published, ev)
	return nil
}

func TestWorkspace_Display(t *testing.T) {
	tmpDir := t.TempDir()
	ws, err := workspace.New(tmpDir)
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	bus := &mockBus{}
	deps := Deps{
		Prompts:   prompts.NewLoader(""),
		Bus:       bus,
		Workspace: ws,
	}

	err = Workspace(context.Background(), []string{}, deps)
	if err != nil {
		t.Fatalf("Workspace() failed: %v", err)
	}

	if len(bus.published) != 1 {
		t.Fatalf("expected 1 event, got %d", len(bus.published))
	}

	ev, ok := bus.published[0].(events.SystemEvent)
	if !ok {
		t.Fatalf("expected SystemEvent, got %T", bus.published[0])
	}

	expected := fmt.Sprintf("Current workspace: %s", ws.Root().Abs())
	if ev.Text != expected {
		t.Errorf("expected message %q, got %q", expected, ev.Text)
	}
}

func TestWorkspace_Change(t *testing.T) {
	tmpDir1 := t.TempDir()
	tmpDir2 := t.TempDir()

	ws, err := workspace.New(tmpDir1)
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	bus := &mockBus{}
	changeCalled := false
	var changedPath string

	deps := Deps{
		Prompts:   prompts.NewLoader(""),
		Bus:       bus,
		Workspace: ws,
		OnWorkspaceChange: func(ctx context.Context, path string) error {
			changeCalled = true
			changedPath = path
			return nil
		},
	}

	err = Workspace(context.Background(), []string{tmpDir2}, deps)
	if err != nil {
		t.Fatalf("Workspace() failed: %v", err)
	}

	if !changeCalled {
		t.Error("OnWorkspaceChange was not called")
	}

	if changedPath != tmpDir2 {
		t.Errorf("expected path %q, got %q", tmpDir2, changedPath)
	}

	if len(bus.published) != 1 {
		t.Fatalf("expected 1 event, got %d", len(bus.published))
	}

	ev, ok := bus.published[0].(events.SystemEvent)
	if !ok {
		t.Fatalf("expected SystemEvent, got %T", bus.published[0])
	}

	if ev.Text != fmt.Sprintf("Workspace changed to: %s\nContext cleared. Starting a new session.", tmpDir2) {
		t.Errorf("unexpected message: %q", ev.Text)
	}
}

func TestWorkspace_InvalidArgs(t *testing.T) {
	tmpDir := t.TempDir()
	ws, err := workspace.New(tmpDir)
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	bus := &mockBus{}
	deps := Deps{
		Prompts:   prompts.NewLoader(""),
		Bus:       bus,
		Workspace: ws,
	}

	err = Workspace(context.Background(), []string{"arg1", "arg2"}, deps)
	if err == nil {
		t.Fatal("expected error for too many arguments")
	}

	userErr, ok := err.(*UserError)
	if !ok {
		t.Fatalf("expected UserError, got %T", err)
	}

	if userErr.Public != "Usage: /workspace [path]" {
		t.Errorf("unexpected error message: %q", userErr.Public)
	}
}

func TestWorkspace_NoWorkspace(t *testing.T) {
	bus := &mockBus{}
	deps := Deps{
		Prompts:   prompts.NewLoader(""),
		Bus:       bus,
		Workspace: nil,
	}

	err := Workspace(context.Background(), []string{}, deps)
	if err != nil {
		t.Fatalf("Workspace() failed: %v", err)
	}

	if len(bus.published) != 1 {
		t.Fatalf("expected 1 event, got %d", len(bus.published))
	}

	ev, ok := bus.published[0].(events.ErrorEvent)
	if !ok {
		t.Fatalf("expected ErrorEvent, got %T", bus.published[0])
	}

	if ev.Summary != "Workspace is not initialized." {
		t.Errorf("unexpected error message: %q", ev.Summary)
	}
}

func TestWorkspace_ChangeNotSupported(t *testing.T) {
	tmpDir := t.TempDir()
	ws, err := workspace.New(tmpDir)
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	bus := &mockBus{}
	deps := Deps{
		Prompts:           prompts.NewLoader(""),
		Bus:               bus,
		Workspace:         ws,
		OnWorkspaceChange: nil, // Not supported
	}

	err = Workspace(context.Background(), []string{"/tmp"}, deps)
	if err != nil {
		t.Fatalf("Workspace() failed: %v", err)
	}

	if len(bus.published) != 1 {
		t.Fatalf("expected 1 event, got %d", len(bus.published))
	}

	ev, ok := bus.published[0].(events.ErrorEvent)
	if !ok {
		t.Fatalf("expected ErrorEvent, got %T", bus.published[0])
	}

	if ev.Summary != "Workspace changes are not supported in this mode." {
		t.Errorf("unexpected error message: %q", ev.Summary)
	}
}
