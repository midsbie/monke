package tui

import (
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/midsbie/monke/internal/transcript"
	"github.com/midsbie/monke/internal/types"
)

func RenderVertical(blocks ...string) string {
	return strings.Join(normalizeRenderSlice(blocks), "\n")
}

func RenderHorizontal(blocks ...string) string {
	return strings.Join(blocks, "")
}

type StringBuilder struct {
	b strings.Builder
}

func (sb *StringBuilder) Write(s string) {
	if s != "" {
		sb.b.WriteString(s)
	}
}

func (sb *StringBuilder) WriteLine(s string) {
	if s != "" {
		sb.b.WriteString(s)
		sb.b.WriteString("\n")
	}
}

func (sb *StringBuilder) String() string {
	return sb.b.String()
}

func CountLines(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

func HumanDuration(ms int64) string {
	switch {
	case ms >= 10_000:
		return fmt.Sprintf("%.0fs", float64(ms)/1000.0)
	case ms >= 1000:
		return fmt.Sprintf("%.1fs", float64(ms)/1000.0)
	case ms > 0:
		return fmt.Sprintf("%dms", ms)
	default:
		return ""
	}
}

func bulletStyleForToolState(s transcript.ToolState) lipgloss.Style {
	switch s {
	case transcript.ToolDone:
		return styleToolDone
	case transcript.ToolCanceled:
		return styleToolCanceled
	case transcript.ToolRunning:
		return styleToolRunning
	case transcript.ToolPending:
		return styleToolPending
	default:
		return styleWarn
	}
}

func toolStateLabel(s transcript.ToolState) string {
	switch s {
	case transcript.ToolDone:
		return "ok"
	case transcript.ToolCanceled:
		return "cancelled"
	case transcript.ToolRunning:
		return "running"
	case transcript.ToolPending:
		return "pending"
	default:
		return "error"
	}
}

func RenderStatusChip(reason types.StopReason) string {
	var badge, phrase string

	switch reason {
	case types.StopReasonEndTurn:
		badge, phrase = RenderBadge(BadgeOK, "OK"), "Turn concluded"
	case types.StopReasonMaxTurnExceeded:
		badge, phrase = RenderBadge(BadgeDanger, "STOP"), "Maximum turns reached"
	case types.StopReasonCancelled:
		badge, phrase = RenderBadge(BadgeWarn, "CANCEL"), "Turn cancelled"
	case types.StopReasonError:
		badge, phrase = RenderBadge(BadgeDanger, "ERROR"), "Turn failed"
	default:
		badge, phrase = RenderBadge(BadgeWarn, "STOP"), "Turn concluded"
	}

	s := styleStatusBadge.Render(badge) + styleStatusPhrase.Render(phrase)
	return styleMessage.Render(s)
}

type Badge int

const (
	BadgeOK = iota
	BadgeWarn
	BadgeDanger
)

func RenderBadge(badge Badge, s string) string {
	switch badge {
	case BadgeOK:
		return styleBadgeOK.Render(s)
	case BadgeWarn:
		return styleBadgeWarn.Render(s)
	case BadgeDanger:
		return styleBadgeDanger.Render(s)
	default:
		return s
	}
}

type transcriptRenderer struct {
	defaultStyle         lipgloss.Style
	asstMarkdownRenderer *markdownRenderer
	userMarkdownRenderer *markdownRenderer
}

func NewTranscriptRenderer() transcriptRenderer {
	asstMdRenderer, err := newMarkdownRenderer()
	if err != nil {
		slog.Warn("Failed to initialize assistant markdown renderer, using plain text fallback", "error", err)
	}

	userMdRenderer, err := newUserMarkdownRenderer()
	if err != nil {
		slog.Warn("Failed to initialize user markdown renderer, using plain text fallback", "error", err)
	}

	return transcriptRenderer{
		defaultStyle:         lipgloss.NewStyle(),
		asstMarkdownRenderer: asstMdRenderer,
		userMarkdownRenderer: userMdRenderer,
	}
}

func (r *transcriptRenderer) Render(ce transcript.Entry, le transcript.Entry) string {
	var s string

	switch v := ce.(type) {
	case transcript.User:
		s = r.renderUser(v)
	case transcript.Assistant:
		s = r.renderAssistant(v)
	case transcript.Tool:
		s = r.renderTool(v)
	case transcript.StatusEntry:
		s = r.renderStatus(v)
	case transcript.SystemEntry:
		s = r.renderSystem(v)
	case transcript.ErrorEntry:
		s = r.renderError(v)
	default:
		s = r.renderUnknown(ce)
	}

	return r.style(ce, le).Render(s)
}

func (r *transcriptRenderer) RenderAssistantChunk(v string) string {
	return styleMessage.Render(styleAssistant.Render(strings.TrimSpace(v)))
}

func (r *transcriptRenderer) style(ce transcript.Entry, le transcript.Entry) lipgloss.Style {
	if _, ok := ce.(transcript.Tool); ok {
		if _, wasTool := le.(transcript.Tool); wasTool {
			return styleToolSectionBegin
		}

		return styleToolSection
	}

	if _, wasTool := le.(transcript.Tool); wasTool {
		return styleToolSectionEnd
	}

	return r.defaultStyle
}

func (r *transcriptRenderer) renderUser(v transcript.User) string {
	text := strings.TrimSpace(v.Text)

	// Commands are rendered differently
	if strings.HasPrefix(text, "/") {
		return styleCommandPrompt.Render(promptCommand) + styleCommand.Render(text)
	}

	var lines []string
	// Try markdown rendering with user color scheme
	if r.userMarkdownRenderer != nil {
		rendered, err := r.userMarkdownRenderer.Render(text)
		if err == nil {
			lines = strings.Split(strings.TrimRight(rendered, "\n"), "\n")
		} else {
			slog.Debug("User markdown rendering failed, falling back to plain text", "error", err)
		}
	}

	// Fallback to plain rendering
	if lines == nil {
		lines = strings.Split(text, "\n")
	}

	userLineStyle := lipgloss.NewStyle().Foreground(cUser)
	for i, line := range lines {
		lines[i] = styleUserPrompt.Render(promptUser) + userLineStyle.Render(line)
	}

	return styleMessage.Render(strings.Join(lines, "\n"))
}

func (r *transcriptRenderer) renderAssistant(v transcript.Assistant) string {
	normalized := normalizeAssistantContent(v.Text)

	// Try markdown rendering if available
	if r.asstMarkdownRenderer != nil {
		rendered, err := r.asstMarkdownRenderer.Render(normalized)
		if err == nil {
			return rendered
		}
		slog.Debug("Markdown rendering failed, falling back to plain text", "error", err)
	}

	// Fallback to plain text rendering
	return r.RenderAssistantChunk(normalized)
}

func (r *transcriptRenderer) renderTool(v transcript.Tool) string {
	switch v.State {
	case transcript.ToolPending:
		return r.renderToolPending(v)
	case transcript.ToolRunning:
		return r.renderToolRunning(v)
	case transcript.ToolDone, transcript.ToolCanceled:
		return r.renderToolComplete(v)
	default:
		slog.Warn("Unknown tool state found while rendering transcript entry",
			"entry", v,
			"tool", v)
		return ""
	}
}

func (r *transcriptRenderer) renderToolPending(v transcript.Tool) string {
	return r.renderToolExecution(v)
}
func (r *transcriptRenderer) renderToolRunning(v transcript.Tool) string {
	return r.renderToolExecution(v)
}
func (r *transcriptRenderer) renderToolComplete(v transcript.Tool) string {
	return r.renderToolExecution(v)
}

func (r *transcriptRenderer) renderToolExecution(v transcript.Tool) string {
	bullet := styleBullet.Render("•")

	var head StringBuilder
	head.Write(styleToolName.Render(v.Name))

	state := toolStateLabel(v.State)
	if state != "" {
		head.Write(" [" + bulletStyleForToolState(v.State).Render(state) + "]")
	}

	if v.Summary != "" {
		head.Write(": " + styleToolSummary.Render(v.Summary))
	}

	if ms := v.Duration().Milliseconds(); ms > 0 {
		head.Write(" " + styleToolDuration.Render("("+HumanDuration(ms)+")"))
	}

	var sb StringBuilder
	sb.Write(RenderHorizontal(bullet, head.String()))

	if v.PermissionText != "" {
		sb.Write(styleToolPermissionText.Render(v.PermissionText))
	}

	if out := strings.TrimRight(v.Output, "\n"); out != "" {
		mode := v.DisplayMode
		if mode == 0 {
			mode = types.ToolDisplayFull
		}

		switch mode {
		case types.ToolDisplaySummaryOnly:
			// Do not render tool output; header and summary are sufficient.
		case types.ToolDisplaySummaryWithSnippet:
			snippet := snippetLines(out, maxToolSnippetLines)
			if snippet != "" {
				rendered := snippet
				if r.asstMarkdownRenderer != nil && v.Format == types.ContentFormatMarkdown {
					if md, err := r.asstMarkdownRenderer.Render(snippet); err == nil {
						rendered = md
					} else {
						slog.Debug("Tool markdown rendering failed, falling back to plain text", "error", err)
					}
				}
				sb.Write(styleToolOutput.Render(rendered))
			}
		case types.ToolDisplayFull:
			fallthrough
		default:
			display := truncateLines(out, maxToolFullLines)
			rendered := display
			if r.asstMarkdownRenderer != nil && v.Format == types.ContentFormatMarkdown {
				if md, err := r.asstMarkdownRenderer.Render(display); err == nil {
					rendered = md
				} else {
					slog.Debug("Tool markdown rendering failed, falling back to plain text", "error", err)
				}
			}
			sb.Write(styleToolOutput.Render(rendered))
		}
	}

	return sb.String()
}

func (r *transcriptRenderer) renderStatus(v transcript.StatusEntry) string {
	return RenderStatusChip(v.StopReason)
}

func (r *transcriptRenderer) renderSystem(v transcript.SystemEntry) string {
	return styleMessage.Render(styleSystem.Render(v.Text))
}

func (r *transcriptRenderer) renderError(v transcript.ErrorEntry) string {
	summary := strings.TrimSpace(v.Summary)
	if summary == "" {
		summary = "An unexpected error occurred."
	}

	badgeLabel := "ERROR"
	if v.Source != "" {
		badgeLabel = strings.ToUpper(string(v.Source))
	}

	m := styleStatusPhrase.Render(summary)
	if v.Detail != "" {
		m = RenderVertical(m, styleStatusPhrase.Render(strings.TrimSpace(v.Detail)))
	}

	line := lipgloss.JoinHorizontal(lipgloss.Top, RenderBadge(BadgeDanger, badgeLabel), m)
	return styleMessage.Render(line)
}

func (r *transcriptRenderer) renderUnknown(e transcript.Entry) string {
	slog.Warn("Unknown type found while rendering transcript entry", "entry", e)
	return styleMessage.Render(styleError.Render("[Unknown entry type]"))
}

func normalizeRenderSlice(blocks []string) []string {
	out := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if b != "" {
			out = append(out, b)
		}
	}
	return out
}

var excessiveNewlines = regexp.MustCompile(`\n{3,}`)

// normalizeAssistantContent collapses excessive newlines in LLM output while preserving
// paragraph structure. Reduces 3+ consecutive newlines to exactly 2 (one blank line).
func normalizeAssistantContent(s string) string {
	s = strings.TrimSpace(s)
	s = excessiveNewlines.ReplaceAllString(s, "\n\n")

	var buf strings.Builder
	for i, line := range strings.Split(s, "\n") {
		if i > 0 {
			buf.WriteByte('\n')
		}
		buf.WriteString(strings.TrimRight(line, " \t"))
	}

	return buf.String()
}

const (
	maxToolSnippetLines = 10
	maxToolFullLines    = 200
)

func snippetLines(s string, max int) string {
	if max <= 0 || s == "" {
		return ""
	}

	lines := strings.Split(s, "\n")
	if len(lines) <= max {
		return s
	}

	hidden := len(lines) - max
	snippet := strings.Join(lines[:max], "\n")
	return snippet + fmt.Sprintf("\n\n… (output truncated; %d more lines hidden)", hidden)
}

func truncateLines(s string, max int) string {
	if max <= 0 || s == "" {
		return ""
	}

	lines := strings.Split(s, "\n")
	if len(lines) <= max {
		return s
	}

	return strings.Join(lines[:max], "\n") + "\n\n… (output truncated)"
}
