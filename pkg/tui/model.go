package tui

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rs/zerolog/log"
)

type Model struct {
	// Layout
	width, height int
	vp            viewport.Model // transcript
	ta            textarea.Model // input
	showModal     bool
	modal         AuthModal

	// Data
	header     string
	transcript strings.Builder
	usage      struct {
		In, Out, Cached              int
		MsgsUser, MsgsAsst, MsgsTool int
	}

	// Keymap
	keys KeyMap

	// Spinner
	sp       spinner.Model
	spActive bool

	// Callbacks
	onSubmit func(s string) tea.Cmd
	onAuth   func(allow bool) tea.Cmd
	onQuit   func() tea.Cmd
}

// Options pattern
type Option func(*Model)

func WithHeader(h string) Option                  { return func(m *Model) { m.header = h } }
func WithSubmit(fn func(s string) tea.Cmd) Option { return func(m *Model) { m.onSubmit = fn } }
func WithQuit(fn func() tea.Cmd) Option           { return func(m *Model) { m.onQuit = fn } }
func WithAuth(fn func(allow bool) tea.Cmd) Option { return func(m *Model) { m.onAuth = fn } }

func NewModel(opts ...Option) *Model {
	ta := textarea.New()
	ta.Placeholder = "Ask Monke..."
	ta.ShowLineNumbers = false
	ta.SetWidth(80)
	ta.SetHeight(1)
	ta.Focus()

	vp := viewport.New(80, 10)
	vp.SetContent("")

	m := Model{
		vp:     vp,
		ta:     ta,
		keys:   DefaultKeyMap(),
		header: "",
	}

	m.appendTranscript(`Monke interactive session started

Type /help for a list of commands or just start asking questions.

`)

	// Spinner setup
	m.sp = spinner.New()
	m.sp.Spinner = spinner.Dot

	for _, o := range opts {
		o(&m)
	}

	return &m
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.recalcLayout()
		return m, nil

	case tea.KeyMsg:
		// Modal interactions first
		if m.showModal {
			switch msg.String() {
			case "enter":
				allow := m.modal.DefaultAllow
				m.showModal = false
				if m.onAuth != nil {
					return m, m.onAuth(allow)
				}
				return m, nil
			case "y":
				m.showModal = false
				if m.onAuth != nil {
					return m, m.onAuth(true)
				}
				return m, nil
			case "n", "esc":
				m.showModal = false
				if m.onAuth != nil {
					return m, m.onAuth(false)
				}
				return m, nil
			}
			return m, nil
		}

		// Global key handling when modal hidden
		switch msg.String() {
		case "enter":
			s, err := m.appendTranscriptLn(m.ta.Value())
			if err != nil {
				return m, nil
			}

			// Commit user input to transcript
			m.usage.MsgsUser++
			m.ta.Reset()
			m.updateHeader()
			if m.onSubmit != nil {
				return m, m.onSubmit(s)
			}

			return m, nil
		case "ctrl+j":
			m.ta.InsertString("\n")
			m.recalcLayout()
			return m, nil
		case "ctrl+c":
			if m.onQuit != nil {
				return m, m.onQuit()
			}
			return m, CmdSend(QuitMsg{})
		case "esc":
			// Clear input on ESC when not in modal
			m.ta.Reset()
			m.recalcLayout()
			return m, nil
		}

		// Route others to children
		var cmd tea.Cmd
		m.ta, cmd = m.ta.Update(msg)
		m.recalcLayout()
		return m, cmd

	case AgentTextChunkMsg:
		if _, err := m.appendTranscriptLn(msg.Text); err != nil {
			m.vp.GotoBottom()
		}
		return m, nil

	case AgentTextDoneMsg:
		m.usage.MsgsAsst++
		m.updateHeader()
		return m, nil

	case UsageMsg:
		m.usage.In = msg.In
		m.usage.Out = msg.Out
		m.usage.Cached = msg.Cached
		m.updateHeader()
		return m, nil

	case ToolStartMsg:
		m.usage.MsgsTool++
		line := fmt.Sprintf("• %s", msg.Name)
		if msg.Preview != "" {
			line = fmt.Sprintf("• %s: %s", msg.Name, msg.Preview)
		}

		if _, err := m.appendTranscriptLn(styleTool.Render(line)); err != nil {
			m.updateHeader()
		}

		return m, nil

	case ToolEndMsg:
		line := fmt.Sprintf("  [Tool ended: %s]", msg.Name)
		if msg.Summary != "" {
			line = fmt.Sprintf("  [%s] %s", msg.Name, msg.Summary)
		}
		m.appendTranscriptLn(styleTool.Render(line))
		return m, nil

	case ToolAuthRequestMsg:
		m.modal = AuthModal{Title: msg.Name, Preview: msg.Preview, DefaultAllow: false}
		m.showModal = true
		return m, nil

	case ToolAuthResultMsg:
		// Result already handled via onAuth callback; just close if still open
		m.showModal = false
		return m, nil

	case ErrorMsg:
		m.appendTranscriptLn(styleError.Render("Error: ") + msg.Err.Error())
		return m, nil

	case StatusMsg:
		if msg.Header != "" {
			m.header = msg.Header
		}
		return m, nil

	case SpinnerStartMsg:
		log.Debug().Msgf("SpinnerStartMsg: spActive=%v", m.spActive)
		m.spActive = true
		return m, m.sp.Tick

	case SpinnerStopMsg:
		m.spActive = false
		return m, nil

	case QuitMsg:
		return m, tea.Quit
	}

	// Delegate viewport updates by default
	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	if m.spActive {
		var scmd tea.Cmd
		m.sp, scmd = m.sp.Update(msg)
		if scmd != nil {
			if cmd == nil {
				cmd = scmd
			} else {
				cmd = tea.Batch(cmd, scmd)
			}
		}
	}
	return m, cmd
}

func (m *Model) View() string {
	body := m.vp.View()
	hdr := m.header

	var input, help string
	if m.spActive {
		hdr = m.sp.View() + "Thinking\n\n" + hdr
	}

	if !m.spActive && !m.showModal {
		input = m.ta.View()
		help = m.helpLine()
	}

	header := styleHeader.Render(hdr)
	out := strings.Join([]string{body, header, input, help}, "\n")

	if m.showModal {
		out = drawModal(out, m.modal.View())
	}

	return out
}

func (m *Model) recalcLayout() {
	if m.width <= 0 || m.height <= 0 {
		return
	}

	headerH := 1
	inputH := min(max(m.ta.LineCount(), 1), 10)
	helpH := 1 // help text line
	// Available space for transcript content
	maxBody := max(m.height-headerH-inputH-helpH, 0)
	// Grow viewport only as content grows, up to available space
	lines := m.transcriptLineCount()
	bodyH := min(maxBody, lines)
	m.vp.Width = m.width
	m.vp.Height = bodyH
	m.ta.SetWidth(m.width)
	m.ta.SetHeight(inputH)

	log.Debug().Msgf("recalcLayout: w=%d h=%d bodyH=%d inputH=%d lines=%d", m.width, m.height, bodyH, inputH, lines)
	log.Debug().Msg(m.transcript.String())
}

func (m *Model) appendTranscript(s string) {
	m.transcript.WriteString(s)
	m.vp.SetContent(m.transcript.String())
	m.recalcLayout()
}

func (m *Model) appendTranscriptLn(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errEmptyMessage
	}

	m.appendTranscript(s + "\n")
	return s, nil
}

func (m *Model) updateHeader() {
	m.header = fmt.Sprintf("[m:%d][a:%d][t:%d]  [i:%d][o:%d][c:%d]",
		m.usage.MsgsUser, m.usage.MsgsAsst, m.usage.MsgsTool, m.usage.In, m.usage.Out, m.usage.Cached)
}

// transcriptLineCount returns a simple count of lines in the transcript content,
// based on newline characters. This is an approximation and does not account for wrapping.
func (m *Model) transcriptLineCount() int {
	s := m.transcript.String()
	if s == "" {
		return 0
	}

	n := 1
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			n++
		}
	}
	return n
}

func (m *Model) helpLine() string {
	parts := []string{
		helpItem("RET", "submit"),
		helpItem("C-j", "newline"),
		helpItem("ESC", "clear"),
		helpItem("C-c", "quit"),
	}
	// spacing between items; final line tinted with styleHelp (acts as a base)
	return styleHelp.Render("  " + strings.Join(parts, "   "))
}
