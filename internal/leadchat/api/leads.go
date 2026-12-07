package api

import (
	"net/http"
	"strconv"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	queryLimit        = "limit"
	defaultAuditLimit = 50
	maxAuditLimit     = 200
)

type startRequest struct {
	Project string `json:"project"`
	Model   string `json:"model"`
}

func (h handler) listLeads(w http.ResponseWriter, _ *http.Request, user string) {
	projects, models := h.deps.Projects.Execute()
	writeJSON(w, http.StatusOK, leadsResponse{
		Leads:    sessionsJSON(h.deps.List.Execute(user)),
		Terminal: terminalsJSON(h.deps.Terminal.Execute(h.deps.Now())),
		Projects: projectsJSON(projects),
		Models:   orEmpty(models),
	})
}

func (h handler) startLead(w http.ResponseWriter, r *http.Request, user string) {
	var req startRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	info, err := h.deps.Start.Execute(r.Context(), user, req.Project, req.Model)
	if err != nil {
		writeUseCaseError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, newSessionDetail(info))
}

func (h handler) auditLog(w http.ResponseWriter, r *http.Request, user string) {
	limit := clampAuditLimit(r.URL.Query().Get(queryLimit))
	page := h.deps.Audit.Execute(user, limit)
	writeJSON(w, http.StatusOK, auditResponse{Entries: auditJSON(page.Entries, h.deps.Redact), Partial: page.Partial})
}

func clampAuditLimit(raw string) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return defaultAuditLimit
	}
	if n > maxAuditLimit {
		return maxAuditLimit
	}
	return n
}

func recentAuditEntries(entries []domain.AuditEntry, limit int) []domain.AuditEntry {
	if len(entries) > limit {
		return entries[:limit]
	}
	return entries
}
