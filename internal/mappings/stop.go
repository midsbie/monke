package mappings

import (
	acp "github.com/coder/acp-go-sdk"
	"github.com/midsbie/monke/internal/types"
)

// StopReasonToACP converts an internal types.StopReason to acp.StopReason,
// enriching metadata with discriminators when internal types are more granular
// than the ACP protocol supports.
//
// Note: The ACP protocol does not define an "unknown" stop reason, so unknown
// values default to end_turn. This is semantically imperfect but unavoidable
// given the protocol's constraints.
func StopReasonToACP(s types.StopReason, meta map[string]any) (acp.StopReason, map[string]any) {
	var reason acp.StopReason

	switch s {
	case types.StopReasonCancelled:
		reason = acp.StopReasonCancelled
	case types.StopReasonToolDenied:
		reason = acp.StopReasonCancelled
		// Enrich meta with discriminator since ACP can't distinguish tool denial from manual cancellation
		if meta == nil {
			meta = make(map[string]any)
		}
		meta["stop_reason_detail"] = "tool_denied"
	case types.StopReasonError:
		reason = acp.StopReasonCancelled
	case types.StopReasonEndTurn:
		reason = acp.StopReasonEndTurn
	case types.StopReasonMaxTurnExceeded:
		reason = acp.StopReasonMaxTurnRequests
	case types.StopReasonNone:
		fallthrough
	default:
		// ACP has no "unknown" stop reason, so we default to end_turn
		reason = acp.StopReasonEndTurn
	}

	return reason, meta
}

// ACPToStopReason converts acp.StopReason to internal types.StopReason,
// using metadata discriminators to recover precise internal types when available.
func ACPToStopReason(sr acp.StopReason, meta map[string]any) types.StopReason {
	// Check for fine-grained discriminators first
	if sr == acp.StopReasonCancelled && meta != nil {
		if detail, ok := meta["stop_reason_detail"].(string); ok {
			switch detail {
			case "tool_denied":
				return types.StopReasonToolDenied
			}
		}
	}

	// Fallback to coarse-grained mapping
	switch sr {
	case acp.StopReasonCancelled:
		return types.StopReasonCancelled
	case acp.StopReasonEndTurn:
		return types.StopReasonEndTurn
	case acp.StopReasonMaxTurnRequests:
		return types.StopReasonMaxTurnExceeded
	default:
		return types.StopReasonNone
	}
}
