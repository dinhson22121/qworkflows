package app

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEveryPageRendersWithoutFormatErrors(t *testing.T) {
	handler := newTestHandler(t)
	paths := []string{"/", "/workspace", "/history", "/chat", "/usage", "/usage?days=7", "/agents/missing", "/no-such-page"}
	for _, lang := range []string{"vi", "en"} {
		for _, path := range paths {
			req := authedRequest(t, path)
			req.Header.Set("Accept-Language", lang)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if strings.Contains(rec.Body.String(), "%!") {
				t.Errorf("%s %s: page contains a format error", lang, path)
			}
		}
	}
}
