package api

import (
	"errors"
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

type errorMapping struct {
	target error
	status int
	code   string
}

var useCaseErrors = []errorMapping{
	{application.ErrNotFound, http.StatusNotFound, codeNotFound},
	{application.ErrInvalidProject, http.StatusBadRequest, codeInvalidProject},
	{application.ErrInvalidModel, http.StatusBadRequest, codeInvalidModel},
	{application.ErrEmptyText, http.StatusBadRequest, codeEmptyText},
	{application.ErrTextTooLong, http.StatusRequestEntityTooLarge, codeTextTooLong},
	{application.ErrSessionStopped, http.StatusConflict, codeSessionStopped},
	{application.ErrUnknownRequest, http.StatusConflict, codeUnknownRequest},
	{application.ErrInvalidAnswers, http.StatusBadRequest, codeInvalidAnswers},
	{application.ErrInvalidDecision, http.StatusBadRequest, codeInvalidDecision},
	{application.ErrLeadNotReady, http.StatusConflict, codeLeadNotReady},
	{application.ErrLeadBusy, http.StatusConflict, codeLeadBusy},
	{application.ErrUnsupportedPlatform, http.StatusNotImplemented, codeUnsupportedPlatform},
	{application.ErrDeliveryFailed, http.StatusBadGateway, codeDeliveryFailed},
	{application.ErrTooManySessions, http.StatusTooManyRequests, codeTooManySessions},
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
