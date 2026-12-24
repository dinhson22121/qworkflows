package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const (
	queryAfter          = "after"
	queryLimit          = "limit"
	queryTail           = "tail"
	defaultMessageLimit = 500
	minMessageLimit     = 1
	maxMessageLimit     = 2000
	contentJSON         = "application/json"
	cacheNoStore        = "no-store"
)

var (
	errNegativeCursor = errors.New("cursor must be >= 0")
	errInvalidLimit   = errors.New("limit must be >= 1")
	errInvalidTail    = errors.New("tail must be between 1 and 2000")
	errTailConflict   = errors.New("tail cannot be combined with after or limit")
)

type messagesResponse struct {
	Agent              agentJSON     `json:"agent"`
	Messages           []messageJSON `json:"messages"`
	HasMore            bool          `json:"hasMore"`
	NextAfter          int64         `json:"nextAfter"`
	HistoryUnavailable bool          `json:"historyUnavailable"`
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
	Activity     string    `json:"activity"`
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
	query, err := parseMessageQuery(r)
	if err != nil {
		http.Error(w, "invalid messages query", http.StatusBadRequest)
		return
	}
	detail, found := h.deps.Get.Execute(id, query, h.deps.Now())
	if !found {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, messagesResponse{
		Agent:              agentDTO(detail.Summary),
		Messages:           messageDTOs(detail.Messages),
		HasMore:            detail.HasMore,
		NextAfter:          detail.NextAfter,
		HistoryUnavailable: detail.HistoryUnavailable,
	})
}

func parseMessageQuery(r *http.Request) (application.MessageQuery, error) {
	values := r.URL.Query()
	if _, tail := values[queryTail]; tail {
		return parseTailQuery(values)
	}
	return parseCursorQuery(values)
}

func parseTailQuery(values url.Values) (application.MessageQuery, error) {
	if hasParam(values, queryAfter, queryLimit) {
		return application.MessageQuery{}, errTailConflict
	}
	tail, err := strconv.Atoi(values.Get(queryTail))
	if err != nil || tail < minMessageLimit || tail > maxMessageLimit {
		return application.MessageQuery{}, errInvalidTail
	}
	return application.MessageQuery{Limit: tail, Tail: true}, nil
}

func parseCursorQuery(values url.Values) (application.MessageQuery, error) {
	after, err := parseAfter(values)
	if err != nil {
		return application.MessageQuery{}, err
	}
	limit, err := parseLimit(values)
	if err != nil {
		return application.MessageQuery{}, err
	}
	return application.MessageQuery{AfterSeq: after, Limit: limit}, nil
}

func hasParam(values url.Values, names ...string) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		_, present := values[name]
		return present
	})
}

func parseLimit(values url.Values) (int, error) {
	if !hasParam(values, queryLimit) {
		return defaultMessageLimit, nil
	}
	limit, err := strconv.Atoi(values.Get(queryLimit))
	if err != nil || limit < minMessageLimit {
		return 0, errInvalidLimit
	}
	return min(limit, maxMessageLimit), nil
}

func parseAfter(values url.Values) (int64, error) {
	if !hasParam(values, queryAfter) {
		return 0, nil
	}
	after, err := strconv.ParseInt(values.Get(queryAfter), 10, 64)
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
		Description:  domain.Redact(s.Description),
		Model:        s.Model,
		ModelFamily:  s.ModelFamily,
		Activity:     s.Activity.Kind,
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
