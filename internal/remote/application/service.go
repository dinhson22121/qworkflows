package application

import (
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

const (
	downloadTTL        = 10 * time.Minute
	deviceValidity     = 2 * 365 * 24 * time.Hour
	idBytes            = 8
	downloadTokenBytes = 16
)

var (
	ErrDownloadGone = errors.New("download is gone or expired")
	ErrBlocked      = errors.New("remote access is blocked")
)

type Observer func(fingerprint string)

type pendingDownload struct {
	download domain.Download
	served   map[string]bool
	expires  time.Time
}

type Service struct {
	store     Store
	authority Authority
	auditor   Auditor
	clock     func() time.Time
	observe   Observer

	adminMu   sync.Mutex
	mu        sync.RWMutex
	state     domain.State
	byPrint   map[string]domain.Device
	seen      map[string]bool
	downloads map[string]pendingDownload
}

func NewService(store Store, authority Authority, auditor Auditor, clock func() time.Time) *Service {
	return &Service{
		store:     store,
		authority: authority,
		auditor:   auditor,
		clock:     clock,
		observe:   func(string) {},
		byPrint:   map[string]domain.Device{},
		seen:      map[string]bool{},
		downloads: map[string]pendingDownload{},
	}
}

func (s *Service) OnChange(observe Observer) {
	s.observe = observe
}

func (s *Service) Open(host string) error {
	s.adminMu.Lock()
	defer s.adminMu.Unlock()
	state, err := s.store.LoadState()
	if err != nil {
		return err
	}
	if err := s.authority.Prepare(host, state.Host != host, len(state.Devices) > 0); err != nil {
		return fmt.Errorf("prepare remote certificates: %w", err)
	}
	state.Host = host
	if err := s.store.SaveState(state); err != nil {
		return err
	}
	s.publish(state)
	return nil
}

func (s *Service) publish(state domain.State) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := make(map[string]domain.Device, len(state.Devices))
	for _, d := range state.Devices {
		if live, ok := s.byPrint[d.Fingerprint]; ok {
			d.LastSeen, d.LastAddr = live.LastSeen, live.LastAddr
		}
		index[d.Fingerprint] = d
	}
	s.state = state
	s.byPrint = index
}

func (s *Service) Admit(fingerprint string, now time.Time) (domain.Device, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	device, ok := s.byPrint[fingerprint]
	switch {
	case !ok, !device.ActiveAt(now):
		return domain.Device{}, domain.ErrDeviceNotAllowed
	case s.state.Blocked:
		return domain.Device{}, ErrBlocked
	}
	return device, nil
}

func (s *Service) Touch(fingerprint, addr string, now time.Time) {
	s.mu.Lock()
	device, ok := s.byPrint[fingerprint]
	if !ok {
		s.mu.Unlock()
		return
	}
	device.LastSeen = now
	device.LastAddr = addr
	s.byPrint[fingerprint] = device
	first := !s.seen[fingerprint]
	s.seen[fingerprint] = true
	s.mu.Unlock()
	if first {
		s.auditor.Record("first-connection", device.ID, device.Name)
	}
}

func (s *Service) ServerCertificate() (*tls.Certificate, error) {
	return s.authority.ServerCertificate()
}

func (s *Service) DeviceRoots() *x509.CertPool {
	return s.authority.DeviceRoots()
}

func (s *Service) Devices() []domain.Device {
	s.mu.RLock()
	defer s.mu.RUnlock()
	devices := make([]domain.Device, 0, len(s.state.Devices))
	for _, d := range s.state.Devices {
		if live, ok := s.byPrint[d.Fingerprint]; ok {
			d = live
		}
		devices = append(devices, d)
	}
	return devices
}

func (s *Service) Status() (host string, blocked bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Host, s.state.Blocked
}

type Added struct {
	Token    string
	Password string
	Device   domain.Device
	Files    []string
}

func (s *Service) AddDevice(name string, access domain.Access, kind domain.Kind) (Added, error) {
	s.adminMu.Lock()
	defer s.adminMu.Unlock()
	name, err := domain.ValidateDeviceName(name)
	if err != nil {
		return Added{}, err
	}
	id, err := randomHex(idBytes)
	if err != nil {
		return Added{}, err
	}
	now := s.clock()
	download, err := s.authority.IssueDevice(id, name, kind)
	if err != nil {
		return Added{}, err
	}
	device := domain.Device{ID: id, Name: name, Access: access, Fingerprint: download.Fingerprint, Added: now, Expires: now.Add(deviceValidity)}
	if err := s.saveWith(s.state.With(device)); err != nil {
		return Added{}, err
	}
	token, err := randomHex(downloadTokenBytes)
	if err != nil {
		return Added{}, err
	}
	s.mu.Lock()
	s.downloads[token] = pendingDownload{download: download, served: map[string]bool{}, expires: now.Add(downloadTTL)}
	s.mu.Unlock()
	s.auditor.Record("add", id, name)
	return Added{Token: token, Password: download.Password, Device: device, Files: fileNames(download.Files)}, nil
}

func fileNames(files []domain.File) []string {
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, f.Name)
	}
	return names
}

func (s *Service) ReadDownload(token, name string) (domain.File, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending, ok := s.downloads[token]
	if !ok || !s.clock().Before(pending.expires) {
		delete(s.downloads, token)
		return domain.File{}, ErrDownloadGone
	}
	file, found := findFile(pending.download.Files, name)
	if !found || pending.served[name] {
		return domain.File{}, ErrDownloadGone
	}
	pending.served[name] = true
	if len(pending.served) == len(pending.download.Files) {
		delete(s.downloads, token)
	}
	return file, nil
}

func findFile(files []domain.File, name string) (domain.File, bool) {
	for _, f := range files {
		if f.Name == name {
			return f, true
		}
	}
	return domain.File{}, false
}

func (s *Service) SetAccess(id string, access domain.Access) error {
	s.adminMu.Lock()
	defer s.adminMu.Unlock()
	device, ok := s.state.Find(id)
	if !ok {
		return domain.ErrDeviceNotFound
	}
	device.Access = access
	if err := s.saveWith(s.state.Replace(device)); err != nil {
		return err
	}
	if access == domain.AccessView {
		s.observe(device.Fingerprint)
	}
	s.auditor.Record("change", device.ID, device.Name)
	return nil
}

func (s *Service) Remove(id string) error {
	s.adminMu.Lock()
	defer s.adminMu.Unlock()
	device, ok := s.state.Find(id)
	if !ok {
		return domain.ErrDeviceNotFound
	}
	if err := s.saveWith(s.state.Without(id)); err != nil {
		return err
	}
	s.observe(device.Fingerprint)
	s.auditor.Record("remove", device.ID, device.Name)
	return nil
}

func (s *Service) SetBlocked(blocked bool) error {
	s.adminMu.Lock()
	defer s.adminMu.Unlock()
	state := s.state
	state.Blocked = blocked
	if err := s.saveWith(state); err != nil {
		return err
	}
	if blocked {
		for _, d := range state.Devices {
			s.observe(d.Fingerprint)
		}
		s.auditor.Record("block", "", "")
		return nil
	}
	s.auditor.Record("allow", "", "")
	return nil
}

func (s *Service) saveWith(state domain.State) error {
	if err := s.store.SaveState(state); err != nil {
		return err
	}
	s.publish(state)
	return nil
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
