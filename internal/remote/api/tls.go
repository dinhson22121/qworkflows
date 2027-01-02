package api

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"time"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

var (
	errNoClientCertificate  = errors.New("no client certificate")
	errNotClientCertificate = errors.New("certificate is not valid for client authentication")
)

type TLSService interface {
	ServerCertificate() (*tls.Certificate, error)
	DeviceRoots() *x509.CertPool
	Admit(fingerprint string, now time.Time) (domain.Device, error)
}

func NewTLSConfig(service TLSService, now func() time.Time) *tls.Config {
	return &tls.Config{
		MinVersion:             tls.VersionTLS13,
		ClientAuth:             tls.RequireAndVerifyClientCert,
		ClientCAs:              service.DeviceRoots(),
		SessionTicketsDisabled: true,
		NextProtos:             []string{"h2", "http/1.1"},
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			return service.ServerCertificate()
		},
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 {
				return errNoClientCertificate
			}
			leaf := state.PeerCertificates[0]
			if !hasClientAuth(leaf) {
				return errNotClientCertificate
			}
			_, err := service.Admit(domain.Fingerprint(leaf.Raw), now())
			return err
		},
	}
}

func hasClientAuth(cert *x509.Certificate) bool {
	for _, usage := range cert.ExtKeyUsage {
		if usage == x509.ExtKeyUsageClientAuth {
			return true
		}
	}
	return false
}

func PeerFingerprint(state *tls.ConnectionState) (string, bool) {
	if state == nil || len(state.PeerCertificates) == 0 {
		return "", false
	}
	return domain.Fingerprint(state.PeerCertificates[0].Raw), true
}
