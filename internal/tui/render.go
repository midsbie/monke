package tui

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/midsbie/monke/internal/transcript"
	"github.com/midsbie/monke/internal/types"
)

func RenderVertical(blocks ...string) string {
	return strings.Join(blocks, "\n")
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

// RenderStatusChip renders a status chip with icon, phrase, and semantic tone
func RenderStatusChip(reason types.StopReason) string {
	var icon, phrase string
	var tone lipgloss.Style

	switch reason {
	case types.StopReasonEndTurn:
		icon, phrase, tone = "●", "Turn concluded", styleStatusOK
	case types.StopReasonMaxTurnExceeded:
		icon, phrase, tone = "■", "Maximum turns reached", styleStatusStop
	case types.StopReasonCancelled:
		icon, phrase, tone = "✕", "Turn cancelled", styleStatusCancel
	case types.StopReasonError:
		icon, phrase, tone = "⚠", "Turn failed", styleStatusStop
	case types.StopReasonUnknown:
		fallthrough
	default:
		icon, phrase, tone = "∙", "Status unknown", styleStatusInfo
	}

	inner := RenderHorizontal(styleStatusIcon.Render(icon), styleStatusPhrase.Render(phrase))
	return tone.Render(inner)
}

type transcriptRenderer struct {
}

func (r *transcriptRenderer) Render(e transcript.Entry) string {
	switch v := e.(type) {
	case transcript.User:
		return r.renderUser(v)
	case transcript.Assistant:
		return r.renderAssistant(v)
	case transcript.Tool:
		return r.renderTool(v)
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

func (r *transcriptRenderer) RenderAssistantChunk(v string) string {
	return styleAssistant.Render(v)
}

func (r *transcriptRenderer) renderUser(v transcript.User) string {
	if strings.HasPrefix(v.Text, "/") {
		return styleCommand.Render(v.Text)
	}
	return styleUser.Render("> " + v.Text)
}

func (r *transcriptRenderer) renderAssistant(v transcript.Assistant) string {
	return r.RenderAssistantChunk(v.Text)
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
	var lb StringBuilder
	lb.Write("⏳ " + v.Name)
	if v.Preview != "" {
		lb.Write(": " + v.Preview)
	}
	return styleTool.Render(lb.String())
}

func (r *transcriptRenderer) renderToolRunning(v transcript.Tool) string {
	var lb StringBuilder
	lb.Write("⚙️  " + v.Name)
	if v.Preview != "" {
		lb.Write(": " + v.Preview)
	}
	return styleTool.Render(lb.String())
}

func (r *transcriptRenderer) renderToolComplete(v transcript.Tool) string {
	var lb StringBuilder
	if v.State == transcript.ToolDone {
		lb.Write("✓ " + v.Name)
	} else {
		lb.Write("✗ " + v.Name)
	}
	if v.Summary != "" {
		lb.Write(": " + v.Summary)
	}
	ms := v.Duration().Milliseconds()
	if ms > 0 {
		lb.Write(fmt.Sprintf(" (%dms)", ms))
	}

	sb := StringBuilder{}
	sb.Write(styleTool.Render(lb.String()))

	// Only add newline and output if output is non-empty
	if output := strings.TrimRight(v.Output, "\n"); output != "" {
		sb.Write("\n" + output)
	}
	return sb.String()
}

func (r *transcriptRenderer) renderStatus(v transcript.StatusEntry) string {
	return RenderStatusChip(v.StopReason)
}

func (r *transcriptRenderer) renderSystem(v transcript.SystemEntry) string {
	return styleSystem.Render(v.Text)
}

func (r *transcriptRenderer) renderError(v transcript.ErrorEntry) string {
	return styleError.Render("⚠️  " + v.Msg)
}

func (r *transcriptRenderer) renderUnknown(e transcript.Entry) string {
	slog.Warn("Unknown type found while rendering transcript entry", "entry", e)
	return styleError.Render("[Unknown entry type]")
}
