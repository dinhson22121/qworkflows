package api

import (
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
	"github.com/dinhson22121/qworkflows/internal/remote/application"
	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

var noticeKeys = map[string]bool{
	"devices.notice.added":   true,
	"devices.notice.access":  true,
	"devices.notice.removed": true,
	"devices.notice.blocked": true,
	"devices.notice.allowed": true,
}

type viewState struct {
	Added  *application.Added
	Kind   domain.Kind
	Notice string
	Error  string
}

type option struct {
	Value string
	Label string
}

type deviceRow struct {
	ID          string
	Name        string
	AccessLabel string
	CanWrite    bool
	NextAccess  string
	NextLabel   string
	Added       string
	Expires     string
	LastSeen    string
	LastAddr    string
}

type fileRow struct {
	Name string
}

type addedView struct {
	Name     string
	Token    string
	Password string
	Kind     string
	Files    []fileRow
	Commands string
	HasCmds  bool
}

type devicesView struct {
	web.Page
	Configured   bool
	Origin       string
	ListenAddr   string
	Listening    bool
	RuntimeError string
	Blocked      bool
	Rows         []deviceRow
	Added        *addedView
	Notice       string
	Error        string
	Kinds        []option
	NoDevices    bool
}

func noticeFromQuery(r *http.Request) string {
	key := r.URL.Query().Get("notice")
	if noticeKeys[key] {
		return key
	}
	return ""
}

func (h devicesHandler) buildView(page web.Page, state viewState) devicesView {
	view := devicesView{
		Page:   page,
		Kinds:  []option{{Value: string(domain.KindWindows), Label: "devices.kind.windows"}, {Value: string(domain.KindIPhone), Label: "devices.kind.iphone"}, {Value: string(domain.KindOther), Label: "devices.kind.other"}},
		Notice: state.Notice,
		Error:  state.Error,
	}
	view.Configured = h.deps.Settings.Enabled()
	view.Origin = h.deps.Settings.Origin()
	view.ListenAddr = h.deps.Settings.Addr
	if h.deps.Runtime != nil {
		status := h.deps.Runtime()
		view.Listening, view.RuntimeError = status.Listening, status.Error
	}
	if h.deps.Manager != nil {
		_, view.Blocked = h.deps.Manager.Status()
		view.Rows = deviceRows(page, h.deps.Manager.Devices())
	}
	view.NoDevices = len(view.Rows) == 0
	if state.Added != nil {
		view.Added = addedFor(*state.Added, state.Kind)
	}
	return view
}

func deviceRows(page web.Page, devices []domain.Device) []deviceRow {
	rows := make([]deviceRow, 0, len(devices))
	for _, d := range devices {
		rows = append(rows, rowFor(page, d))
	}
	return rows
}

func rowFor(page web.Page, d domain.Device) deviceRow {
	row := deviceRow{ID: d.ID, Name: d.Name, CanWrite: d.CanWrite(), Added: formatTime(page, d.Added), Expires: formatTime(page, d.Expires), LastSeen: formatTime(page, d.LastSeen), LastAddr: addressOnly(d.LastAddr)}
	if d.CanWrite() {
		row.AccessLabel, row.NextAccess, row.NextLabel = "devices.access.write", string(domain.AccessView), "devices.access.make_view"
	} else {
		row.AccessLabel, row.NextAccess, row.NextLabel = "devices.access.view", string(domain.AccessWrite), "devices.access.make_write"
	}
	return row
}

func formatTime(page web.Page, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format(page.T("devices.time_format"))
}

func addressOnly(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return host
}

func addedFor(added application.Added, kind domain.Kind) *addedView {
	view := &addedView{Name: added.Device.Name, Token: added.Token, Password: added.Password, Kind: string(kind)}
	for _, name := range added.Files {
		view.Files = append(view.Files, fileRow{Name: name})
	}
	if kind == domain.KindWindows {
		view.Commands = strings.Join(domain.WindowsInstallCommands(added.Device.ID), "\n")
		view.HasCmds = true
	}
	return view
}
