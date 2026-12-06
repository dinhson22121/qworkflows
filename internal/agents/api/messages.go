package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const (
	queryAfter   = "after"
	contentJSON  = "application/json"
	cacheNoStore = "no-store"
)

var errNegativeCursor = errors.New("cursor must be >= 0")

type messagesResponse struct {
	Agent    agentJSON     `json:"agent"`
	Messages []messageJSON `json:"messages"`
}

type agentJSON struct {
	ID           string    `json:"id"`
	ParentID     string    `json:"parentId"`
	Kind         string    `json:"kind"`
	Project      string    `json:"project"`
	AgentType    string    `json:"agentType"`
	Description  string    `json:"description"`
	Model        string    `json:"model"`
	ModelFamily  string    `json:"modelFamily"`
	Team         string    `json:"team"`
	Status       string    `json:"status"`
	TokensTotal  int64     `json:"tokensTotal"`
	Epoch        int       `json:"epoch"`
	LastActivity time.Time `json:"lastActivity"`
}

type messageJSON struct {
	Seq       int64  `json:"seq"`
	Role      string `json:"role"`
	Text      string `json:"text"`
	ToolName  string `json:"toolName"`
	Result    string `json:"result"`
	HasResult bool   `json:"hasResult"`
	IsError   bool   `json:"isError"`
}

func (h handler) messages(w http.ResponseWriter, r *http.Request) {
	id, ok := agentIDFrom(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	after, err := parseAfter(r)
	if err != nil {
		http.Error(w, "invalid after cursor", http.StatusBadRequest)
		return
	}
	detail, found := h.deps.Get.Execute(id, after, h.deps.Now())
	if !found {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, messagesResponse{
		Agent:    agentDTO(detail.Summary),
		Messages: messageDTOs(detail.Messages),
	})
}

func parseAfter(r *http.Request) (int64, error) {
	values, present := r.URL.Query()[queryAfter]
	if !present {
		return 0, nil
	}
	after, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil {
		return 0, err
	}
	if after < 0 {
		return 0, errNegativeCursor
	}
	return after, nil
}

func agentDTO(s application.Summary) agentJSON {
	return agentJSON{
		ID:           s.ID,
		ParentID:     s.ParentID,
		Kind:         s.Kind,
		Project:      s.Project,
		AgentType:    s.AgentType,
		Description:  s.Description,
		Model:        s.Model,
		ModelFamily:  s.ModelFamily,
		Team:         s.Team,
		Status:       s.Status,
		TokensTotal:  s.Tokens.Total(),
		Epoch:        s.Epoch,
		LastActivity: s.LastActivity,
	}
}

func messageDTOs(messages []domain.Message) []messageJSON {
	out := make([]messageJSON, 0, len(messages))
	for _, msg := range messages {
		out = append(out, messageDTO(msg))
	}
	return out
}

func messageDTO(msg domain.Message) messageJSON {
	return messageJSON{
		Seq:       msg.Seq,
		Role:      msg.Role,
		Text:      domain.Redact(msg.Text),
		ToolName:  msg.ToolName,
		Result:    domain.Redact(msg.Result),
		HasResult: msg.HasResult,
		IsError:   msg.IsError,
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	h := w.Header()
	h.Set("Content-Type", contentJSON)
	h.Set("Cache-Control", cacheNoStore)
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("encode json response: %v", err)
	}
}
