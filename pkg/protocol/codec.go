package protocol

import (
	"encoding/json"
	"fmt"
)

// Encode creates a protocol message with the given type and payload
func Encode(msgType MessageType, payload interface{}) ([]byte, error) {
	msg := Message{
		Version: Version,
		Type:    msgType,
		Payload: payload,
	}
	return json.Marshal(msg)
}

// Decode parses a protocol message and returns the type and payload
func Decode(data []byte) (MessageType, interface{}, error) {
	var envelope Message
	if err := json.Unmarshal(data, &envelope); err != nil {
		return "", nil, fmt.Errorf("failed to decode message envelope: %w", err)
	}

	// Check version compatibility
	if envelope.Version != Version {
		return "", nil, fmt.Errorf("unsupported protocol version: %s (expected %s)", envelope.Version, Version)
	}

	// Decode payload based on message type
	payloadBytes, err := json.Marshal(envelope.Payload)
	if err != nil {
		return "", nil, fmt.Errorf("failed to re-marshal payload: %w", err)
	}

	var payload interface{}
	switch envelope.Type {
	// Client → Server
	case MsgTypeCreateSession:
		var p CreateSessionRequest
		if err := json.Unmarshal(payloadBytes, &p); err != nil {
			return "", nil, fmt.Errorf("failed to decode CreateSessionRequest: %w", err)
		}
		payload = &p
	case MsgTypeSendUserMessage:
		var p SendUserMessageRequest
		if err := json.Unmarshal(payloadBytes, &p); err != nil {
			return "", nil, fmt.Errorf("failed to decode SendUserMessageRequest: %w", err)
		}
		payload = &p
	case MsgTypeAuthorizeTool:
		var p AuthorizeToolRequest
		if err := json.Unmarshal(payloadBytes, &p); err != nil {
			return "", nil, fmt.Errorf("failed to decode AuthorizeToolRequest: %w", err)
		}
		payload = &p
	case MsgTypeCloseSession:
		var p CloseSessionRequest
		if err := json.Unmarshal(payloadBytes, &p); err != nil {
			return "", nil, fmt.Errorf("failed to decode CloseSessionRequest: %w", err)
		}
		payload = &p

	// Server → Client
	case MsgTypeSessionCreated:
		var p CreateSessionResponse
		if err := json.Unmarshal(payloadBytes, &p); err != nil {
			return "", nil, fmt.Errorf("failed to decode CreateSessionResponse: %w", err)
		}
		payload = &p
	case MsgTypeAssistantChunk:
		var p AssistantChunkEvent
		if err := json.Unmarshal(payloadBytes, &p); err != nil {
			return "", nil, fmt.Errorf("failed to decode AssistantChunkEvent: %w", err)
		}
		payload = &p
	case MsgTypeAssistantDone:
		var p AssistantDoneEvent
		if err := json.Unmarshal(payloadBytes, &p); err != nil {
			return "", nil, fmt.Errorf("failed to decode AssistantDoneEvent: %w", err)
		}
		payload = &p
	case MsgTypeToolStart:
		var p ToolStartEvent
		if err := json.Unmarshal(payloadBytes, &p); err != nil {
			return "", nil, fmt.Errorf("failed to decode ToolStartEvent: %w", err)
		}
		payload = &p
	case MsgTypeToolEnd:
		var p ToolEndEvent
		if err := json.Unmarshal(payloadBytes, &p); err != nil {
			return "", nil, fmt.Errorf("failed to decode ToolEndEvent: %w", err)
		}
		payload = &p
	case MsgTypeUsage:
		var p UsageEvent
		if err := json.Unmarshal(payloadBytes, &p); err != nil {
			return "", nil, fmt.Errorf("failed to decode UsageEvent: %w", err)
		}
		payload = &p
	case MsgTypeTerminated:
		var p TerminatedEvent
		if err := json.Unmarshal(payloadBytes, &p); err != nil {
			return "", nil, fmt.Errorf("failed to decode TerminatedEvent: %w", err)
		}
		payload = &p
	case MsgTypeError:
		var p ErrorEvent
		if err := json.Unmarshal(payloadBytes, &p); err != nil {
			return "", nil, fmt.Errorf("failed to decode ErrorEvent: %w", err)
		}
		payload = &p
	case MsgTypeAuthRequest:
		var p AuthRequestEvent
		if err := json.Unmarshal(payloadBytes, &p); err != nil {
			return "", nil, fmt.Errorf("failed to decode AuthRequestEvent: %w", err)
		}
		payload = &p

	default:
		return "", nil, fmt.Errorf("unknown message type: %s", envelope.Type)
	}

	return envelope.Type, payload, nil
}
