package tui

import (
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"strings"
	"time"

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

func HumanDuration(d time.Duration) string {
	// Round to .1s precision to prevent truncation edge cases. As an example, without
	// accounting for precision, a duration of 59.96s would render as "60.0s", whereas we want
	// it to be "1m0.0s".
	seconds := math.Round(d.Seconds()*10) / 10
	d = time.Duration(seconds*1000) * time.Millisecond

	switch {
	case d < time.Minute:
		return fmt.Sprintf("%.1fs", seconds)
	case d < time.Hour:
		m := int(d.Minutes())
		s := seconds - float64(m*60)
		return fmt.Sprintf("%dm%.1fs", m, s)
	default:
		h := int(d.Hours())
		m := int(d.Minutes()) % 60
		s := seconds - float64(h*3600) - float64(m*60)
		return fmt.Sprintf("%dh%dm%.1fs", h, m, s)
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

func RenderStatusChip(reason types.StopReason, dur time.Duration) string {
	var badge, phrase string

	switch reason {
	case types.StopReasonEndTurn:
		badge, phrase = RenderBadge(BadgeOK, "OK"), "Turn concluded"
	case types.StopReasonMaxTurnExceeded:
		badge, phrase = RenderBadge(BadgeDanger, "STOP"), "Maximum turns reached"
	case types.StopReasonCancelled:
		badge, phrase = RenderBadge(BadgeWarn, "CANCEL"), "Turn cancelled"
	case types.StopReasonToolDenied:
		badge, phrase = RenderBadge(BadgeWarn, "STOP"), "Tool denied - what would you like to do instead?"
	case types.StopReasonError:
		badge, phrase = RenderBadge(BadgeDanger, "ERROR"), "Turn failed"
	default:
		badge, phrase = RenderBadge(BadgeWarn, "STOP"), "Turn concluded"
	}

	phraseText := phrase
	if dur > 0 {
		d := HumanDuration(dur)
		phraseText = fmt.Sprintf("%s %s", phrase, styleTurnStatusDuration.Render("("+d+")"))
	}

	s := styleStatusBadge.Render(badge) + styleStatusPhrase.Render(phraseText)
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
	width                int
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
		asstMarkdownRenderer: asstMdRenderer,
		userMarkdownRenderer: userMdRenderer,
	}
}

func (r *transcriptRenderer) SetWidth(width int) {
	slog.Debug("Setting transcript renderer width", "width", width)
	r.width = width
}

func (r *transcriptRenderer) Render(e transcript.Entry) string {
	switch v := e.(type) {
	case transcript.User:
		return r.renderUser(v)
	case transcript.Assistant:
		return r.renderAssistant(v)
	case transcript.Tool:
		return r.renderToolBlock([]transcript.Tool{v})
	case transcript.ToolBlock:
		return r.renderToolBlock(v.Tools())
	case transcript.StatusEntry:
		return r.renderStatus(v)
	case transcript.SystemEntry:
		return r.renderSystem(v)
	case transcript.ErrorEntry:
		return r.renderError(v)
	default:
		return r.renderUnknown(e)
	}
}

func (r *transcriptRenderer) renderUser(v transcript.User) string {
	text := normalizeMessage(v.Text)

	// Commands are rendered differently. Note that we purposely do NOT wrap the command text in
	// styleMessage because the command execution is expected to produce output.
	if strings.HasPrefix(text, "/") {
		return promptCommand + styleCommand.Render(text)
	}

	return r.renderMarkdown(text, r.userMarkdownRenderer, &styleUser)
}

func (r *transcriptRenderer) renderAssistant(v transcript.Assistant) string {
	text := normalizeMessage(v.Text)
	return r.renderMarkdown(text, r.asstMarkdownRenderer, &styleAssistant)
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

	// Calculate duration based on tool state
	if v.State.IsRunning() {
		if !v.StartAt.IsZero() {
			ms := time.Since(v.StartAt)
			if ms > 0 {
				head.Write(" " + styleTurnDurationActive.Render("("+HumanDuration(ms)+")"))
			}
		}
	} else if !v.StartAt.IsZero() && !v.EndAt.IsZero() {
		ms := v.Duration()
		if ms > 0 {
			head.Write(" " + styleToolDuration.Render("("+HumanDuration(ms)+")"))
		}
	}

	var sb StringBuilder
	sb.Write(RenderHorizontal(bullet, head.String()))

	if v.Preview != "" {
		sb.Write(styleToolPreviewText.Render(v.Preview))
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
	return RenderStatusChip(v.StopReason, v.Duration)
}

func (r *transcriptRenderer) renderSystem(v transcript.SystemEntry) string {
	return styleSystem.Render(v.Text)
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

func (r *transcriptRenderer) renderToolBlock(tools []transcript.Tool) string {
	if len(tools) == 0 {
		return ""
	}

	lines := make([]string, 0, len(tools))
	for _, t := range tools {
		lines = append(lines, r.renderToolExecution(t))
	}

	block := strings.Join(lines, "\n")
	return styleToolBlock.Render(block)
}

func (r *transcriptRenderer) renderMarkdown(text string, renderer *markdownRenderer, style *lipgloss.Style) string {
	content := text
	if renderer != nil {
		rendered, err := renderer.Render(text)
		if err == nil {
			content = rendered
		} else {
			slog.Debug("Markdown rendering failed, falling back to plain text", "error", err)
		}
	}

	content = strings.TrimRight(content, "\n")
	return style.Width(r.width).Render(content)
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

// normalizeMessage collapses excessive newlines in LLM output while preserving
// paragraph structure. Reduces 3+ consecutive newlines to exactly 2 (one blank line).
func normalizeMessage(s string) string {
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
