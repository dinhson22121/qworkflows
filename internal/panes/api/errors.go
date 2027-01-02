package api

import (
	"errors"
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/panes/application"
	"github.com/dinhson22121/qworkflows/internal/panes/domain"
)

const (
	codeUnauthorized    = "unauthorized"
	codeInvalidRequest  = "invalid_request"
	codeTextEmpty       = "text_empty"
	codeTextTooLong     = "text_too_long"
	codeKeyNotAllowed   = "key_not_allowed"
	codeWritingOff      = "writing_off"
	codePaneNotFound    = "pane_not_found"
	codeQuestionOpen    = "question_open"
	codeQuestionChanged = "question_changed"
	codePasteUnsent     = "paste_unsent"
	codePaneBusy        = "pane_busy"
	codePaneUnavailable = "pane_unavailable"
	codeInternal        = "internal_error"
	headerContentType   = "Content-Type"
	mimeJSON            = "application/json; charset=utf-8"
)

type errorMapping struct {
	target error
	status int
	code   string
}

var useCaseErrors = []errorMapping{
	{application.ErrNotFound, http.StatusNotFound, codePaneNotFound},
	{application.ErrUnavailable, http.StatusServiceUnavailable, codePaneUnavailable},
	{application.ErrWritingOff, http.StatusForbidden, codeWritingOff},
	{domain.ErrEmptyText, http.StatusBadRequest, codeTextEmpty},
	{domain.ErrTextTooLong, http.StatusBadRequest, codeTextTooLong},
	{application.ErrKeyNotAllowed, http.StatusBadRequest, codeKeyNotAllowed},
	{application.ErrQuestionOpen, http.StatusConflict, codeQuestionOpen},
	{application.ErrQuestionChanged, http.StatusConflict, codeQuestionChanged},
	{application.ErrPasteUnsent, http.StatusConflict, codePasteUnsent},
	{application.ErrPaneBusy, http.StatusConflict, codePaneBusy},
}

func mapUseCaseError(err error) (int, string) {
	for _, m := range useCaseErrors {
		if errors.Is(err, m.target) {
			return m.status, m.code
		}
	}
	return http.StatusInternalServerError, codeInternal
}

func writeUseCaseError(w http.ResponseWriter, err error) {
	status, code := mapUseCaseError(err)
	if status == http.StatusInternalServerError {
		logFailure("use case", err)
	}
	writeError(w, status, code)
}
