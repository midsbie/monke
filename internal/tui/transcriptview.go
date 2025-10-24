package tui

import (
	"strings"
	"time"

	"github.com/midsbie/monke/internal/transcript"
)

// TranscriptView maintains a typed view over transcript entries and
// produces context-aware rendered content for the viewport.
//
// Responsibilities:
// - Hold typed entries so context (prev/next kinds) is always available
// - Apply deltas to entries efficiently
// - Render only the affected window with correct context
// - Append the open assistant streaming chunk at the end when present
type TranscriptView struct {
	// Canonical ordered entries (typed)
	nodes []transcript.Entry

	// Cached per-entry render output aligned with nodes
	rendered []string

	// Renderer for individual entries
	renderer transcriptRenderer

	// Open assistant buffer (streaming text)
	openAsstBuf strings.Builder
}

func NewTranscriptView() *TranscriptView {
	return &TranscriptView{
		nodes:    nil,
		rendered: nil,
		renderer: NewTranscriptRenderer(),
	}
}

// ApplyDelta mutates typed nodes based on the delta and re-renders the
// minimal affected range with correct context.
func (tv *TranscriptView) ApplyDelta(d transcript.Delta) {
	if d.Full {
		tv.nodes = tv.nodes[:0]
		if cap(tv.nodes) < len(d.Appended) {
			tv.nodes = make([]transcript.Entry, 0, len(d.Appended))
		}
		tv.nodes = append(tv.nodes, d.Appended...)

		tv.rendered = tv.rendered[:0]
		if cap(tv.rendered) < len(tv.nodes) {
			tv.rendered = make([]string, 0, len(tv.nodes))
		}

		tv.renderAll()
	} else {
		// Incremental appends
		if len(d.Appended) > 0 {
			startIdx := len(tv.nodes)
			tv.nodes = append(tv.nodes, d.Appended...)
			// ensure rendered capacity
			if len(tv.rendered) < len(tv.nodes) {
				// extend to length with empty strings first
				grow := len(tv.nodes) - len(tv.rendered)
				for range grow {
					tv.rendered = append(tv.rendered, "")
				}
			}
			// Re-render from previous tail (to fix boundary) through new end
			from := startIdx
			if from > 0 {
				from = startIdx - 1
			}
			tv.renderRange(from, len(tv.nodes)-1)
		}

		// Sparse in-place updates
		if len(d.Updated) > 0 {
			// Find affected window
			minIdx, maxIdx := len(tv.nodes), -1
			for idx, e := range d.Updated {
				if idx < 0 || idx >= len(tv.nodes) {
					continue
				}
				tv.nodes[idx] = e
				if idx < minIdx {
					minIdx = idx
				}
				if idx > maxIdx {
					maxIdx = idx
				}
			}

			if minIdx >= 0 && minIdx < len(tv.nodes) {
				// Re-render min-1 .. max+1 to capture boundary effects
				from := minIdx
				if from > 0 {
					from = minIdx - 1
				}
				to := maxIdx
				if to < len(tv.nodes)-1 {
					to = maxIdx + 1
				}
				tv.renderRange(from, to)
			}
		}
	}

	// Open assistant buffer
	if d.OpenAsstReset {
		tv.openAsstBuf.Reset()
	}
	if d.OpenAsstAppend != "" {
		tv.openAsstBuf.WriteString(d.OpenAsstAppend)
	}
}

// Content joins the rendered entries plus the open assistant chunk.
func (tv *TranscriptView) Content() string {
	var parts []string
	if body := strings.Join(tv.rendered, "\n"); body != "" {
		parts = append(parts, body)
	}

	if as := tv.openAsstBuf.String(); as != "" {
		ce := transcript.NewAssistant(0, as, time.Now())
		oa := tv.renderer.Render(ce, tv.lastEntry())
		parts = append(parts, oa)
	}

	return strings.Join(parts, "\n")
}

// LineCount returns the line count for the current content.
func (tv *TranscriptView) LineCount() int {
	return CountLines(tv.Content())
}

func (tv *TranscriptView) lastEntry() transcript.Entry {
	li := len(tv.nodes) - 1
	if li < 0 {
		return nil
	}
	return tv.nodes[li]
}

// renderAll renders all nodes with their respective previous-entry context.
func (tv *TranscriptView) renderAll() {
	tv.renderRange(0, len(tv.nodes)-1)
}

// renderRange re-renders nodes in [from, to] inclusive using correct context.
func (tv *TranscriptView) renderRange(from, to int) {
	if from < 0 {
		from = 0
	}
	if from >= len(tv.nodes) || len(tv.nodes) == 0 {
		return
	}
	if to >= len(tv.nodes) {
		to = len(tv.nodes) - 1
	}
	if from > to {
		return
	}

	if len(tv.rendered) < len(tv.nodes) {
		tv.rendered = append(tv.rendered, make([]string, len(tv.nodes)-len(tv.rendered))...)
	} else if len(tv.rendered) > len(tv.nodes) {
		tv.rendered = tv.rendered[:len(tv.nodes)]
	}

	var prev transcript.Entry
	if from > 0 {
		prev = tv.nodes[from-1]
	}

	for i := from; i <= to; i++ {
		e := tv.nodes[i]
		tv.rendered[i] = tv.renderer.Render(e, prev)
		prev = e
	}
}
