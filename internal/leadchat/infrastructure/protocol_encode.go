package infrastructure

import "encoding/json"

const (
	initializeRequestID = "qworkflows-initialize"
	subtypeInitialize   = "initialize"
	roleUser            = "user"
	subtypeSuccess      = "success"
	keyBehavior         = "behavior"
	keyUpdatedInput     = "updatedInput"
	keyMessage          = "message"
	behaviorAllow       = "allow"
	behaviorDeny        = "deny"
)

type userEnvelope struct {
	Type    string      `json:"type"`
	Message userMessage `json:"message"`
}

type userMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type controlResponseEnvelope struct {
	Type     string          `json:"type"`
	Response controlResponse `json:"response"`
}

type controlResponse struct {
	Subtype   string         `json:"subtype"`
	RequestID string         `json:"request_id"`
	Response  map[string]any `json:"response"`
}

func encodeInitialize() ([]byte, error) {
	return json.Marshal(map[string]any{
		"type":       lineControl,
		"request_id": initializeRequestID,
		"request":    map[string]string{"subtype": subtypeInitialize},
	})
}

func encodeUserMessage(text string) ([]byte, error) {
	return json.Marshal(userEnvelope{
		Type:    lineUser,
		Message: userMessage{Role: roleUser, Content: text},
	})
}

func encodeResponse(requestID string, allow bool, message string, original map[string]any) ([]byte, error) {
	if allow {
		return encodeAllow(requestID, original)
	}
	return encodeDeny(requestID, message)
}

func encodeAllow(requestID string, original map[string]any) ([]byte, error) {
	if original == nil {
		original = map[string]any{}
	}
	return encodeControlResponse(requestID, map[string]any{
		keyBehavior:     behaviorAllow,
		keyUpdatedInput: original,
	})
}

func encodeDeny(requestID string, message string) ([]byte, error) {
	return encodeControlResponse(requestID, map[string]any{
		keyBehavior: behaviorDeny,
		keyMessage:  message,
	})
}

func encodeControlResponse(requestID string, payload map[string]any) ([]byte, error) {
	return json.Marshal(controlResponseEnvelope{
		Type: lineControlResp,
		Response: controlResponse{
			Subtype:   subtypeSuccess,
			RequestID: requestID,
			Response:  payload,
		},
	})
}
