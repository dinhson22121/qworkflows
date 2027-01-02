package api

import (
	"encoding/json"
	"net/http"
)

const (
	codeInvalidID           = "invalid_id"
	codeInvalidJSON         = "invalid_json"
	codeInvalidDecision     = "invalid_decision"
	codeInvalidAnswers      = "invalid_answers"
	codeUnsupportedMedia    = "unsupported_media_type"
	codeBodyTooLarge        = "body_too_large"
	codeUnauthorized        = "unauthorized"
	codeViewOnly            = "view_only"
	codeNotFound            = "not_found"
	codeInvalidProject      = "invalid_project"
	codeInvalidModel        = "invalid_model"
	codeEmptyText           = "empty_text"
	codeTextTooLong         = "text_too_long"
	codeSessionStopped      = "session_stopped"
	codeUnknownRequest      = "unknown_request"
	codeLeadNotReady        = "lead_not_ready"
	codeLeadBusy            = "lead_busy"
	codeUnsupportedPlatform = "unsupported_platform"
	codeDeliveryFailed      = "delivery_failed"
	codeTooManySessions     = "too_many_sessions"
	codeInternal            = "internal_error"
	headerContentType       = "Content-Type"
	mimeJSON                = "application/json; charset=utf-8"
)

var errorCodes = []string{
	codeInvalidID, codeInvalidJSON, codeInvalidDecision, codeInvalidAnswers, codeUnsupportedMedia,
	codeBodyTooLarge, codeUnauthorized, codeNotFound, codeInvalidProject,
	codeInvalidModel, codeEmptyText, codeTextTooLong, codeSessionStopped,
	codeUnknownRequest, codeTooManySessions, codeLeadNotReady, codeLeadBusy, codeUnsupportedPlatform,
	codeDeliveryFailed, codeInternal,
}

type errorJSON struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set(headerContentType, mimeJSON)
	w.WriteHeader(status)
	logFailure("encode response", json.NewEncoder(w).Encode(body))
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, errorJSON{Error: code})
}

func orEmpty[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}
