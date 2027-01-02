package application

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"time"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

type memStore struct {
	state   domain.State
	saveErr error
	saves   int
}

func (m *memStore) LoadState() (domain.State, error) { return m.state, nil }

func (m *memStore) SaveState(s domain.State) error {
	if m.saveErr != nil {
		return m.saveErr
	}
	m.saves++
	m.state = s
	return nil
}

type fakeAuthority struct {
	prepared []string
	rotated  []bool
	issued   int
	issueErr error
}

func (f *fakeAuthority) Prepare(host string, rotate, _ bool) error {
	f.prepared = append(f.prepared, host)
	f.rotated = append(f.rotated, rotate)
	return nil
}

func (f *fakeAuthority) ServerCertificate() (*tls.Certificate, error) {
	return &tls.Certificate{}, nil
}

func (f *fakeAuthority) DeviceRoots() *x509.CertPool { return x509.NewCertPool() }

func (f *fakeAuthority) IssueDevice(id, name string, kind domain.Kind) (domain.Download, error) {
	if f.issueErr != nil {
		return domain.Download{}, f.issueErr
	}
	f.issued++
	return domain.Download{Password: "pw", Fingerprint: "fp-" + id, Files: []domain.File{{Name: "file", Content: []byte("x")}}}, nil
}

type recorder struct {
	events []string
}

func (r *recorder) Record(event, deviceID, deviceName string) {
	r.events = append(r.events, event)
}

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

var errStoreDown = errors.New("store down")
