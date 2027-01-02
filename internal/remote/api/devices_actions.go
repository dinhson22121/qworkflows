package api

import (
	"errors"
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
	"github.com/dinhson22121/qworkflows/internal/remote/application"
	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

func (h devicesHandler) page(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusOK, viewState{Notice: noticeFromQuery(r)})
}

func (h devicesHandler) add(w http.ResponseWriter, r *http.Request) {
	m, ok := h.manager(w)
	if !ok || !parseForm(w, r) {
		return
	}
	access, kind, err := parseAddForm(r)
	if err == nil {
		var added application.Added
		added, err = m.AddDevice(r.PostFormValue("name"), access, kind)
		if err == nil {
			h.render(w, r, http.StatusOK, viewState{Added: &added, Kind: kind, Notice: "devices.notice.added"})
			return
		}
	}
	h.render(w, r, http.StatusBadRequest, viewState{Error: addErrorKey(err)})
}

func parseAddForm(r *http.Request) (domain.Access, domain.Kind, error) {
	access, err := domain.ParseAccess(r.PostFormValue("access"))
	if err != nil {
		return "", "", err
	}
	kind, err := domain.ParseKind(r.PostFormValue("kind"))
	return access, kind, err
}

func addErrorKey(err error) string {
	if errors.Is(err, domain.ErrInvalidName) {
		return "devices.error.name"
	}
	return "devices.error.generic"
}

func (h devicesHandler) changeAccess(w http.ResponseWriter, r *http.Request) {
	m, ok := h.manager(w)
	if !ok || !parseForm(w, r) {
		return
	}
	access, err := domain.ParseAccess(r.PostFormValue("access"))
	if err != nil {
		http.Error(w, "invalid access", http.StatusBadRequest)
		return
	}
	redirectOrFail(w, r, m.SetAccess(r.PathValue("id"), access), "devices.notice.access")
}

func (h devicesHandler) remove(w http.ResponseWriter, r *http.Request) {
	m, ok := h.manager(w)
	if !ok {
		return
	}
	redirectOrFail(w, r, m.Remove(r.PathValue("id")), "devices.notice.removed")
}

func (h devicesHandler) block(w http.ResponseWriter, r *http.Request) {
	m, ok := h.manager(w)
	access := web.AccessFrom(r.Context())
	if !ok || !parseForm(w, r) {
		return
	}
	blocked := r.PostFormValue("blocked") == "1"
	if access.Remote {
		h.remoteBlock(w, access, m, blocked)
		return
	}
	key := "devices.notice.allowed"
	if blocked {
		key = "devices.notice.blocked"
	}
	redirectOrFail(w, r, m.SetBlocked(blocked), key)
}

func (h devicesHandler) download(w http.ResponseWriter, r *http.Request) {
	m, ok := h.manager(w)
	if !ok || !parseForm(w, r) {
		return
	}
	file, err := m.ReadDownload(r.PostFormValue("token"), r.PostFormValue("file"))
	if err != nil {
		http.Error(w, "download is gone or expired", http.StatusGone)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+file.Name+`"`)
	_, _ = w.Write(file.Content)
}

func parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return false
	}
	return true
}

func redirectOrFail(w http.ResponseWriter, r *http.Request, err error, noticeKey string) {
	switch {
	case errors.Is(err, domain.ErrDeviceNotFound):
		http.NotFound(w, r)
	case err != nil:
		http.Error(w, "could not save the change", http.StatusInternalServerError)
	default:
		http.Redirect(w, r, devicesPath+"?notice="+noticeKey, http.StatusSeeOther)
	}
}

func (h devicesHandler) remoteBlock(w http.ResponseWriter, access web.Access, m DeviceManager, blocked bool) {
	if access.ViewOnly || !blocked {
		http.Error(w, viewOnlyBody, http.StatusForbidden)
		return
	}
	statusOrFail(w, m.SetBlocked(true))
}

func statusOrFail(w http.ResponseWriter, err error) {
	if err != nil {
		http.Error(w, "could not save the change", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h devicesHandler) render(w http.ResponseWriter, r *http.Request, status int, state viewState) {
	w.Header().Set("Cache-Control", "no-store")
	page := web.NewPage(h.deps.Bundle, r, devicesTitleKey, devicesBodyClass, devicesScripts...).WithNav(devicesNavKey)
	h.deps.Renderer.Render(w, status, devicesTemplate, h.buildView(page, state))
}
