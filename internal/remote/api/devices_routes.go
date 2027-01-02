package api

import (
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
	"github.com/dinhson22121/qworkflows/internal/remote/application"
	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

const (
	devicesPath      = "/devices"
	devicesTemplate  = "devices.html"
	devicesTitleKey  = "devices.title"
	devicesBodyClass = "devices-body"
	devicesNavKey    = "devices"
	maxFormBytes     = 4096
	downloadPath     = "/devices/download"
	notSetUpBody     = "remote access is not set up"
)

var devicesScripts = []string{"devices.js"}

type DeviceManager interface {
	Status() (host string, blocked bool)
	Devices() []domain.Device
	AddDevice(name string, access domain.Access, kind domain.Kind) (application.Added, error)
	ReadDownload(token, name string) (domain.File, error)
	SetAccess(id string, access domain.Access) error
	Remove(id string) error
	SetBlocked(blocked bool) error
}

type RuntimeStatus struct {
	Listening bool
	Error     string
}

type Router interface {
	HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request))
}

type DevicesDeps struct {
	Manager  DeviceManager
	Settings config.RemoteSettings
	Runtime  func() RuntimeStatus
	Renderer *web.Renderer
	Bundle   *i18n.Bundle
}

type devicesHandler struct {
	deps DevicesDeps
}

func RegisterDevices(mux Router, deps DevicesDeps) {
	h := devicesHandler{deps: deps}
	mux.HandleFunc("GET "+devicesPath, localOnly(h.page))
	mux.HandleFunc("POST "+devicesPath, localOnly(h.add))
	mux.HandleFunc("POST /devices/{id}/access", localOnly(h.changeAccess))
	mux.HandleFunc("POST /devices/{id}/remove", localOnly(h.remove))
	mux.HandleFunc("POST "+downloadPath, localOnly(h.download))
	mux.HandleFunc("POST "+pathBlock, h.block)
}

func localOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if web.AccessFrom(r.Context()).Remote {
			http.Error(w, forbiddenBody, http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (h devicesHandler) manager(w http.ResponseWriter) (DeviceManager, bool) {
	if h.deps.Manager == nil {
		http.Error(w, notSetUpBody, http.StatusConflict)
		return nil, false
	}
	return h.deps.Manager, true
}
