package app

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"

	accountsapi "github.com/dinhson22121/qworkflows/internal/accounts/api"
	leadchatdomain "github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
	"github.com/dinhson22121/qworkflows/internal/remote/api"
	"github.com/dinhson22121/qworkflows/internal/remote/application"
	"github.com/dinhson22121/qworkflows/internal/remote/infrastructure"
)

type remoteRuntime struct {
	settings config.RemoteSettings
	service  *application.Service
	tracker  *api.Tracker
	handler  http.Handler

	mu     sync.Mutex
	status api.RuntimeStatus
}

type entryAppender interface {
	Append(entry leadchatdomain.AuditEntry) error
}

type remoteAudit struct {
	audit entryAppender
	now   func() time.Time
}

func (a remoteAudit) Record(event, deviceID, deviceName string) {
	log.Printf("remote audit: event=%s device=%s name=%q", event, deviceID, deviceName)
	user := allDevices
	if deviceID != "" {
		user = accountsapi.DevicePrincipalKey(deviceName, deviceID)
	}
	err := a.audit.Append(leadchatdomain.AuditEntry{
		At:      a.now(),
		User:    user,
		Tool:    remoteAuditTool,
		Summary: event,
		Outcome: leadchatdomain.AuditAllow,
		By:      bySystemRemote,
	})
	if err != nil {
		log.Printf("remote audit: could not write audit log: %v", err)
	}
}

const (
	remoteAuditTool = "remote"
	bySystemRemote  = "system"
	allDevices      = "all devices"
)

func newRemoteRuntime(cfg config.Config, audit entryAppender) (*remoteRuntime, error) {
	store, err := infrastructure.OpenStore(cfg.Remote.Dir)
	if err != nil {
		return nil, err
	}
	service := application.NewService(store, infrastructure.NewAuthority(store, time.Now), remoteAudit{audit: audit, now: time.Now}, time.Now)
	tracker := api.NewTracker()
	service.OnChange(tracker.CloseFor)
	return &remoteRuntime{settings: cfg.Remote, service: service, tracker: tracker}, nil
}

func (r *remoteRuntime) attach(next http.Handler) {
	gate := api.NewGate(api.GateOptions{Service: r.service, Host: r.settings.Authority(), Origin: r.settings.Origin(), Now: time.Now, Next: next})
	r.handler = web.SecurityHeaders(gate, false)
}

func (r *remoteRuntime) snapshot() api.RuntimeStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.status
}

func (r *remoteRuntime) setStatus(status api.RuntimeStatus) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status = status
}

func (r *remoteRuntime) run(ctx context.Context) {
	if err := r.service.Open(r.settings.Host); err != nil {
		log.Printf("remote access is off: %v", err)
		r.setStatus(api.RuntimeStatus{Error: err.Error()})
		return
	}
	err := api.Serve(ctx, api.ServerOptions{
		Addr:    r.settings.Addr,
		Service: r.service,
		Handler: r.handler,
		Limits:  api.DefaultLimits,
		Tracker: r.tracker,
		Now:     time.Now,
		Ready:   func() { r.setStatus(api.RuntimeStatus{Listening: true}) },
	})
	if err != nil && ctx.Err() == nil {
		log.Printf("remote listener on %s is off: %v", r.settings.Addr, err)
		r.setStatus(api.RuntimeStatus{Error: err.Error()})
	}
}

func maybeRemoteRuntime(cfg config.Config, audit entryAppender) (*remoteRuntime, error) {
	if !cfg.Remote.Enabled() {
		return nil, nil
	}
	return newRemoteRuntime(cfg, audit)
}

func registerDevices(mux *http.ServeMux, cfg config.Config, remote *remoteRuntime, remoteErr error, renderer *web.Renderer, bundle *i18n.Bundle) {
	deps := api.DevicesDeps{Settings: cfg.Remote, Renderer: renderer, Bundle: bundle}
	if remote != nil {
		deps.Manager = remote.service
		deps.Runtime = remote.snapshot
	} else if remoteErr != nil {
		deps.Runtime = func() api.RuntimeStatus { return api.RuntimeStatus{Error: remoteErr.Error()} }
	}
	api.RegisterDevices(mux, deps)
}

func devicesNavHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(web.WithDevicesNav(r.Context())))
	})
}
