package application

import (
	"crypto/tls"
	"crypto/x509"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

type Store interface {
	LoadState() (domain.State, error)
	SaveState(domain.State) error
}

type Authority interface {
	Prepare(host string, rotate, hasDevices bool) error
	ServerCertificate() (*tls.Certificate, error)
	DeviceRoots() *x509.CertPool
	IssueDevice(id, name string, kind domain.Kind) (domain.Download, error)
}

type Auditor interface {
	Record(event, deviceID, deviceName string)
}
