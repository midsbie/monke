package mappings

import (
	acp "github.com/coder/acp-go-sdk"
	"github.com/midsbie/monke/internal/types"
)

// StopReasonToACP converts an internal types.StopReason to acp.StopReason.
// Note: The ACP protocol does not define an "unknown" stop reason, so unknown
// values default to end_turn. This is semantically imperfect but unavoidable
// given the protocol's constraints.
func StopReasonToACP(s types.StopReason) acp.StopReason {
	switch s {
	case types.StopReasonCancelled:
		return acp.StopReasonCancelled
	case types.StopReasonError:
		return acp.StopReasonCancelled
	case types.StopReasonEndTurn:
		return acp.StopReasonEndTurn
	case types.StopReasonMaxTurnExceeded:
		return acp.StopReasonMaxTurnRequests
	case types.StopReasonUnknown:
		fallthrough
	default:
		// ACP has no "unknown" stop reason, so we default to end_turn
		return acp.StopReasonEndTurn
	}
}

// ACPToStopReason converts acp.StopReason to internal types.StopReason.
func ACPToStopReason(sr acp.StopReason) types.StopReason {
	switch sr {
	case acp.StopReasonCancelled:
		return types.StopReasonCancelled
	case acp.StopReasonEndTurn:
		return types.StopReasonEndTurn
	case acp.StopReasonMaxTurnRequests:
		return types.StopReasonMaxTurnExceeded
	default:
		return types.StopReasonUnknown
	}
}
