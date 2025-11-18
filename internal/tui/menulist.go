package tui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// MenuItem represents a single selectable option in the list
type MenuItem struct {
	ID          int    // An optional identifier for the option
	Label       string // The main text displayed for the option
	Description string // Optional status text shown when this option is selected
}

// MenuItemSelectedMsg is sent when the user confirms their selection
type MenuItemSelectedMsg struct {
	Index int
	ID    int
}

// MenuList is a numbered list widget with keyboard navigation
type MenuList struct {
	ShowShortcuts bool
	Vertical      bool

	items    []MenuItem
	selected int
}

// NewMenuList creates a new option list with the given options
func NewMenuList(options []MenuItem, initialSelection int) *MenuList {
	if initialSelection < 0 || initialSelection >= len(options) {
		initialSelection = 0
	}
	return &MenuList{
		items:    options,
		selected: initialSelection,
	}
}

// Update handles keyboard navigation and selection
func (ml *MenuList) Update(msg tea.Msg) (*MenuList, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "tab", "right", "down":
			ml.selected = (ml.selected + 1) % len(ml.items)
		case "shift+tab", "left", "up":
			ml.selected = (ml.selected - 1 + len(ml.items)) % len(ml.items)
		case "enter":
			return ml, ml.selectCmd()
		default:
			// Check for number keys (1-9) to select and confirm
			if len(msg.String()) == 1 {
				if num, err := strconv.Atoi(msg.String()); err == nil {
					idx := num - 1
					if idx >= 0 && idx < len(ml.items) {
						ml.selected = idx
						return ml, ml.selectCmd()
					}
				}
			}
		}
	}
	return ml, nil
}

func (ml *MenuList) View() string {
	if ml.Vertical {
		return ml.renderVertical()
	}

	return ml.renderHorizontal()
}

func (ml *MenuList) renderVertical() string {
	lines := make([]string, 0, len(ml.items)*2+2)
	var status string

	for i, opt := range ml.items {
		sel := i == ml.selected
		if sel && opt.Description != "" {
			status = opt.Description
		}
		lines = append(lines, ml.listOption(strconv.Itoa(i+1), opt.Label, sel))
	}

	if status != "" {
		lines = append(lines, "")
		lines = append(lines, styleOptionStatus.Render(status))
	}

	return strings.Join(lines, "\n")
}

func (ml *MenuList) renderHorizontal() string {
	parts := make([]string, 0, len(ml.items))
	for i, opt := range ml.items {
		sel := i == ml.selected
		var style lipgloss.Style
		if sel {
			style = styleOptionActive
		} else {
			style = styleOption
		}

		key := strconv.Itoa(i + 1)
		part := RenderHorizontal(ml.helpListKey(key), " ", style.Render(opt.Label))
		parts = append(parts, part)
	}

	// Use a single space as separator; individual option styles already add
	// right margin for breathing room.
	return strings.Join(parts, " ")
}

// StatusLine returns the description of the selected item rendered with the
// status style. Returns an empty string when there's no description.
func (ml *MenuList) StatusLine() string {
	if ml.selected >= 0 && ml.selected < len(ml.items) {
		if s := ml.items[ml.selected].Description; s != "" {
			return styleOptionStatus.Render(s)
		}
	}
	return ""
}

// Selected returns the currently selected index
func (ml *MenuList) Selected() int {
	return ml.selected
}

// SetSelected sets the selected index programmatically
func (ml *MenuList) SetSelected(idx int) {
	if idx >= 0 && idx < len(ml.items) {
		ml.selected = idx
	}
}

// selectCmd returns a command that sends the OptionSelectedMsg
func (ml *MenuList) selectCmd() tea.Cmd {
	return func() tea.Msg {
		return MenuItemSelectedMsg{
			ID:    ml.items[ml.selected].ID,
			Index: ml.selected,
		}
	}
}

func (ml *MenuList) listOption(key, desc string, selected bool) string {
	var style lipgloss.Style
	if selected {
		style = styleOptionActive
	} else {
		style = styleOption
	}

	if ml.ShowShortcuts {
		return RenderHorizontal(ml.helpListKey(key), " ", style.Render(desc))
	}

	return style.Render(desc)
}

func (ml *MenuList) helpListKey(key string) string {
	return RenderHorizontal(styleHint.Render("["), keyToken(prettyKey(key)), styleHint.Render("]"))
}
