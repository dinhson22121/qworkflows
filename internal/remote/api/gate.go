package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
	"github.com/dinhson22121/qworkflows/internal/remote/application"
	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

const (
	headerOrigin         = "Origin"
	headerFetchSite      = "Sec-Fetch-Site"
	headerFetchMode      = "Sec-Fetch-Mode"
	fetchSiteSame        = "same-origin"
	fetchSiteCross       = "cross-site"
	fetchModeNavigate    = "navigate"
	pathLogin            = "/login"
	pathAuthPrefix       = "/auth/"
	pathDevices          = "/devices"
	pathDevicesPrefix    = "/devices/"
	pathBlock            = "/devices/block"
	pathAPIDevicesPrefix = "/api/devices"
	viewOnlyBody         = "device_view_only"
	forbiddenBody        = "forbidden"
)

type GateOptions struct {
	Service *application.Service
	Host    string
	Origin  string
	Now     func() time.Time
	Next    http.Handler
}

type Gate struct {
	service *application.Service
	host    string
	origin  string
	now     func() time.Time
	next    http.Handler
}

func NewGate(opts GateOptions) http.Handler {
	return &Gate{service: opts.Service, host: normalizeAuthority(opts.Host), origin: opts.Origin, now: opts.Now, next: opts.Next}
}

func (g *Gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	now := g.now()
	fingerprint, ok := PeerFingerprint(r.TLS)
	if !ok {
		http.Error(w, forbiddenBody, http.StatusForbidden)
		return
	}
	device, err := g.service.Admit(fingerprint, now)
	if err != nil {
		http.Error(w, forbiddenBody, http.StatusForbidden)
		return
	}
	if !g.allowed(w, r, device) {
		return
	}
	g.service.Touch(fingerprint, r.RemoteAddr, now)
	access := web.Access{Remote: true, DeviceID: device.ID, DeviceName: device.Name, ViewOnly: !device.CanWrite()}
	g.next.ServeHTTP(w, r.WithContext(web.WithAccess(r.Context(), access)))
}

func (g *Gate) allowed(w http.ResponseWriter, r *http.Request, device domain.Device) bool {
	if normalizeAuthority(r.Host) != g.host {
		http.Error(w, forbiddenBody, http.StatusForbidden)
		return false
	}
	if isReadMethod(r.Method) && r.Header.Get(headerFetchSite) == fetchSiteCross && r.Header.Get(headerFetchMode) != fetchModeNavigate {
		http.Error(w, forbiddenBody, http.StatusForbidden)
		return false
	}
	if !isReadMethod(r.Method) && !g.sameOrigin(r) {
		http.Error(w, forbiddenBody, http.StatusForbidden)
		return false
	}
	if isLoginPath(r.URL.Path) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return false
	}
	if isDevicesPath(r.URL.Path) && !isRemoteBlockRequest(r, device) {
		http.Error(w, forbiddenBody, http.StatusForbidden)
		return false
	}
	if !isReadMethod(r.Method) && !device.CanWrite() {
		http.Error(w, viewOnlyBody, http.StatusForbidden)
		return false
	}
	return true
}

func (g *Gate) sameOrigin(r *http.Request) bool {
	if origin := r.Header.Get(headerOrigin); origin != "" {
		return origin == g.origin
	}
	return r.Header.Get(headerFetchSite) == fetchSiteSame
}

func isReadMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

func isRemoteBlockRequest(r *http.Request, device domain.Device) bool {
	return r.Method == http.MethodPost && r.URL.Path == pathBlock && device.CanWrite()
}

func isLoginPath(path string) bool {
	return path == pathLogin || strings.HasPrefix(path, pathAuthPrefix)
}

func isDevicesPath(path string) bool {
	return path == pathDevices || strings.HasPrefix(path, pathDevicesPrefix) || strings.HasPrefix(path, pathAPIDevicesPrefix)
}

func normalizeAuthority(host string) string {
	return web.WithoutDefaultPort("https", strings.ToLower(host))
}
