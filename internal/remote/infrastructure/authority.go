package infrastructure

import (
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"sync"
	"time"
)

const (
	serverCAPEMFile   = "server-ca.pem"
	serverCAKeyFile   = "server-ca.key"
	serverPEMFile     = "server.pem"
	serverKeyFile     = "server.key"
	deviceCAPEMFile   = "device-ca.pem"
	deviceCAKeyFile   = "device-ca.key"
	serverRenewBefore = 30 * 24 * time.Hour
	renewRetryDelay   = time.Minute
)

var (
	errNotPrepared      = errors.New("remote authority is not prepared")
	errCAMissing        = errors.New("a certificate authority file is missing while devices exist")
	errCAPairIncomplete = errors.New("one file of a certificate authority pair is missing")
	errCANotCA          = errors.New("certificate is not a certificate authority")
	errCAKeyMismatch    = errors.New("certificate and key do not belong together")
	errCAExpired        = errors.New("certificate authority is expired or not yet valid")
	errCAConstraints    = errors.New("server CA name constraints do not match the host")
)

type Authority struct {
	store *Store
	clock func() time.Time

	mu           sync.Mutex
	host         string
	serverCA     keyPair
	server       keyPair
	deviceCA     keyPair
	tlsServer    tls.Certificate
	nextRenewTry time.Time
}

func NewAuthority(store *Store, clock func() time.Time) *Authority {
	return &Authority{store: store, clock: clock}
}

func (a *Authority) Prepare(host string, rotate, hasDevices bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock()
	a.host = host
	if err := a.prepareDeviceCA(now, hasDevices); err != nil {
		return err
	}
	if err := a.prepareServerCA(host, now, rotate, hasDevices); err != nil {
		return err
	}
	return a.renewServerLeaf(host, now, rotate)
}

func (a *Authority) prepareDeviceCA(now time.Time, hasDevices bool) error {
	present, err := pairPresent(a.store, deviceCAPEMFile, deviceCAKeyFile)
	if err != nil {
		return err
	}
	switch {
	case present:
		a.deviceCA, err = a.loadCA(deviceCAPEMFile, deviceCAKeyFile, "", now)
		return err
	case hasDevices:
		return errCAMissing
	}
	ca, err := newDeviceCA(now)
	if err != nil {
		return err
	}
	a.deviceCA = ca
	return a.saveKeyPair(deviceCAPEMFile, deviceCAKeyFile, ca)
}

func (a *Authority) prepareServerCA(host string, now time.Time, rotate, hasDevices bool) error {
	present, err := pairPresent(a.store, serverCAPEMFile, serverCAKeyFile)
	if err != nil {
		return err
	}
	switch {
	case present && !rotate:
		a.serverCA, err = a.loadCA(serverCAPEMFile, serverCAKeyFile, host, now)
		return err
	case present:
		if _, err := a.loadCA(serverCAPEMFile, serverCAKeyFile, "", now); err != nil {
			return err
		}
	case hasDevices:
		return errCAMissing
	}
	return a.createServerCA(host, now)
}

func pairPresent(store *Store, certFile, keyFile string) (bool, error) {
	_, certErr := store.Read(certFile)
	_, keyErr := store.Read(keyFile)
	switch {
	case certErr == nil && keyErr == nil:
		return true, nil
	case errors.Is(certErr, fs.ErrNotExist) && errors.Is(keyErr, fs.ErrNotExist):
		return false, nil
	case errors.Is(certErr, fs.ErrNotExist) || errors.Is(keyErr, fs.ErrNotExist):
		return false, errCAPairIncomplete
	case certErr != nil:
		return false, certErr
	default:
		return false, keyErr
	}
}

func (a *Authority) createServerCA(host string, now time.Time) error {
	ca, err := newServerCA(host, now)
	if err != nil {
		return err
	}
	a.serverCA = ca
	return a.saveKeyPair(serverCAPEMFile, serverCAKeyFile, ca)
}

func (a *Authority) loadCA(certFile, keyFile, host string, now time.Time) (keyPair, error) {
	pair, err := a.loadKeyPair(certFile, keyFile)
	if err != nil {
		return keyPair{}, err
	}
	if err := validateCA(pair, now); err != nil {
		return keyPair{}, fmt.Errorf("%s: %w", certFile, err)
	}
	if host != "" && !constraintsMatch(pair.cert, host) {
		return keyPair{}, fmt.Errorf("%s: %w", certFile, errCAConstraints)
	}
	return pair, nil
}

func validateCA(pair keyPair, now time.Time) error {
	switch {
	case !pair.cert.IsCA || !pair.cert.BasicConstraintsValid:
		return errCANotCA
	case !sameKey(pair.cert, pair.key):
		return errCAKeyMismatch
	case now.Before(pair.cert.NotBefore) || !now.Before(pair.cert.NotAfter):
		return errCAExpired
	}
	return nil
}

func sameKey(cert *x509.Certificate, key *ecdsa.PrivateKey) bool {
	pub, ok := cert.PublicKey.(*ecdsa.PublicKey)
	return ok && pub.Equal(&key.PublicKey)
}

func constraintsMatch(cert *x509.Certificate, host string) bool {
	if !cert.PermittedDNSDomainsCritical {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return len(cert.PermittedDNSDomains) == 1 && cert.PermittedDNSDomains[0] == host &&
			len(cert.PermittedIPRanges) == 0 && len(cert.ExcludedIPRanges) == 2
	}
	return len(cert.PermittedIPRanges) == 1 && cert.PermittedIPRanges[0].IP.Equal(ip) &&
		len(cert.PermittedDNSDomains) == 1 && cert.PermittedDNSDomains[0] == remoteDNSPlaceholder
}

func (a *Authority) renewServerLeaf(host string, now time.Time, force bool) error {
	current, err := a.loadKeyPair(serverPEMFile, serverKeyFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	needsNew := force || errors.Is(err, fs.ErrNotExist) || now.Add(serverRenewBefore).After(current.cert.NotAfter) || current.cert.VerifyHostname(host) != nil
	if !needsNew {
		a.server = current
		a.setTLSServer()
		return nil
	}
	leaf, err := newServerLeaf(a.serverCA, host, now)
	if err != nil {
		return err
	}
	if err := a.saveKeyPair(serverPEMFile, serverKeyFile, leaf); err != nil {
		return err
	}
	a.server = leaf
	a.setTLSServer()
	return nil
}

func (a *Authority) setTLSServer() {
	a.tlsServer = tls.Certificate{
		Certificate: [][]byte{a.server.der, a.serverCA.der},
		PrivateKey:  a.server.key,
		Leaf:        a.server.cert,
	}
}

func (a *Authority) ServerCertificate() (*tls.Certificate, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.server.cert == nil {
		return nil, errNotPrepared
	}
	now := a.clock()
	if now.Add(serverRenewBefore).After(a.server.cert.NotAfter) && !now.Before(a.nextRenewTry) {
		if err := a.renewServerLeaf(a.host, now, true); err != nil {
			a.nextRenewTry = now.Add(renewRetryDelay)
			if !now.Before(a.server.cert.NotAfter) {
				return nil, err
			}
			log.Printf("remote server certificate renewal failed; keeping the current one until %s: %v", a.server.cert.NotAfter.Format(time.RFC3339), err)
		}
	}
	cert := a.tlsServer
	return &cert, nil
}

func (a *Authority) DeviceRoots() *x509.CertPool {
	a.mu.Lock()
	defer a.mu.Unlock()
	pool := x509.NewCertPool()
	pool.AddCert(a.deviceCA.cert)
	return pool
}

func (a *Authority) ServerCAPEM() []byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	return encodeCertPEM(a.serverCA.der)
}

func (a *Authority) saveKeyPair(certFile, keyFile string, pair keyPair) error {
	keyPEM, err := encodeKeyPEM(pair.key)
	if err != nil {
		return err
	}
	if err := a.store.Write(keyFile, keyPEM); err != nil {
		return err
	}
	return a.store.Write(certFile, encodeCertPEM(pair.der))
}

func (a *Authority) loadKeyPair(certFile, keyFile string) (keyPair, error) {
	certData, err := a.store.Read(certFile)
	if err != nil {
		return keyPair{}, err
	}
	keyData, err := a.store.Read(keyFile)
	if err != nil {
		return keyPair{}, err
	}
	cert, der, err := decodeCertPEM(certData)
	if err != nil {
		return keyPair{}, err
	}
	key, err := decodeKeyPEM(keyData)
	if err != nil {
		return keyPair{}, fmt.Errorf("%w: %w", ErrStoreDamaged, err)
	}
	return keyPair{cert: cert, key: key, der: der}, nil
}

func isPrepared(a *Authority) bool {
	return a.deviceCA.cert != nil && a.serverCA.cert != nil
}
