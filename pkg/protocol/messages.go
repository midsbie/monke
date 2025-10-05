package protocol

// Version of the protocol
const Version = "1.0.0"

// MessageType discriminator for protocol messages
type MessageType string

const (
	// Client → Server commands
	MsgTypeCreateSession   MessageType = "create_session"
	MsgTypeSendUserMessage MessageType = "send_user_message"
	MsgTypeAuthorizeTool   MessageType = "authorize_tool"
	MsgTypeCloseSession    MessageType = "close_session"

	// Server → Client events
	MsgTypeSessionCreated MessageType = "session_created"
	MsgTypeAssistantChunk MessageType = "assistant_chunk"
	MsgTypeAssistantDone  MessageType = "assistant_done"
	MsgTypeToolStart      MessageType = "tool_start"
	MsgTypeToolEnd        MessageType = "tool_end"
	MsgTypeUsage          MessageType = "usage"
	MsgTypeTerminated     MessageType = "terminated"
	MsgTypeError          MessageType = "error"
	MsgTypeAuthRequest    MessageType = "auth_request"
)

// Message is the envelope for all protocol messages
type Message struct {
	Version string      `json:"version"`
	Type    MessageType `json:"type"`
	Payload any         `json:"payload"`
}

// Client → Server Commands

type CreateSessionRequest struct {
	MaxRounds int   `json:"max_rounds,omitempty"`
	TimeoutMs int64 `json:"timeout_ms,omitempty"`
}

type CreateSessionResponse struct {
	SessionID string `json:"session_id"`
}

type SendUserMessageRequest struct {
	SessionID string `json:"session_id"`
	Text      string `json:"text"`
}

type AuthorizeToolRequest struct {
	SessionID string `json:"session_id"`
	CorrID    string `json:"corr_id"`
	Allowed   bool   `json:"allowed"`
	Reason    string `json:"reason,omitempty"`
}

type CloseSessionRequest struct {
	SessionID string `json:"session_id"`
}

// Server → Client Events

type AssistantChunkEvent struct {
	SessionID string `json:"session_id"`
	Text      string `json:"text"`
}

type AssistantDoneEvent struct {
	SessionID string `json:"session_id"`
}

type ToolStartEvent struct {
	SessionID string `json:"session_id"`
	CorrID    string `json:"corr_id"`
	Name      string `json:"name"`
	Preview   string `json:"preview"`
}

type ToolEndEvent struct {
	SessionID string         `json:"session_id"`
	CorrID    string         `json:"corr_id"`
	Name      string         `json:"name"`
	Summary   string         `json:"summary"`
	Ms        int64          `json:"ms"`
	Metrics   map[string]int `json:"metrics,omitempty"`
}

type UsageEvent struct {
	SessionID string `json:"session_id"`
	In        int    `json:"in"`
	Out       int    `json:"out"`
	Cached    int    `json:"cached"`
}

type TerminatedEvent struct {
	SessionID string `json:"session_id"`
	Status    string `json:"status"`
}

type ErrorEvent struct {
	SessionID string `json:"session_id"`
	Error     string `json:"error"`
}

type AuthRequestEvent struct {
	SessionID string `json:"session_id"`
	CorrID    string `json:"corr_id"`
	Name      string `json:"name"`
	Preview   string `json:"preview"`
}
