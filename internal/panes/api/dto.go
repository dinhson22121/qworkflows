package api

import (
	"encoding/json"
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/panes/application"
)

type paneJSON struct {
	Name     string   `json:"name"`
	Screen   string   `json:"screen"`
	Columns  int      `json:"columns"`
	Writable bool     `json:"writable"`
	Question string   `json:"question"`
	Keys     []string `json:"keys"`
	Tool     string   `json:"tool"`
}

func paneOf(view application.PaneView) paneJSON {
	return paneJSON{
		Name: view.Name, Screen: view.Screen, Columns: view.Columns,
		Writable: view.Writable, Question: view.Question, Keys: view.Keys, Tool: view.Tool,
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set(headerContentType, mimeJSON)
	w.WriteHeader(status)
	logFailure("encode response", json.NewEncoder(w).Encode(body))
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}
