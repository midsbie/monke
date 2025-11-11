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
	if cmd != nil {
		tu.cmds = append(tu.cmds, cmd)
	}
}

func (tu *CmdBuilder) Batch() tea.Cmd {
	if len(tu.cmds) < 1 {
		return nil
	}

	return tea.Batch(tu.cmds...)
}
