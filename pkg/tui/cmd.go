package tui

import tea "github.com/charmbracelet/bubbletea"

type CmdBuilder struct {
	cmds []tea.Cmd
}

func NewCmdBuilder() *CmdBuilder {
	return &CmdBuilder{}
}

func (tu *CmdBuilder) Append(cmds ...tea.Cmd) {
	tu.cmds = append(tu.cmds, cmds...)
}

func (tu *CmdBuilder) Collect(pred func() tea.Cmd) {
	cmd := pred()
	tu.cmds = append(tu.cmds, cmd)
}

func (tu *CmdBuilder) Build() tea.Cmd {
	// Batch will take care of special cases like nil or single commands.
	return tea.Batch(tu.cmds...)
}
