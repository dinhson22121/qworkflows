package infrastructure

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"time"
)

const (
	caValidity           = 10 * 365 * 24 * time.Hour
	serverLeafValidity   = 397 * 24 * time.Hour
	deviceLeafValidity   = 2 * 365 * 24 * time.Hour
	clockSkew            = time.Hour
	serialBytes          = 16
	remoteDNSPlaceholder = "remote.invalid"
	ipv4Bits             = 32
	ipv6Bits             = 128
	pemTypeEC            = "EC PRIVATE KEY"
	pemTypeCert          = "CERTIFICATE"
)

type keyPair struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	der  []byte
}

func newPrivateKey() (*ecdsa.PrivateKey, error) {
	return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
}

func newSerial() (*big.Int, error) {
	buf := make([]byte, serialBytes)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	buf[0] &= 0x7f
	serial := new(big.Int).SetBytes(buf)
	if serial.Sign() == 0 {
		serial.SetInt64(1)
	}
	return serial, nil
}

func createCertificate(template, parent *x509.Certificate, pub *ecdsa.PublicKey, signer *ecdsa.PrivateKey) (*x509.Certificate, []byte, error) {
	der, err := x509.CreateCertificate(rand.Reader, template, parent, pub, signer)
	if err != nil {
		return nil, nil, err
	}
	cert, err := x509.ParseCertificate(der)
	return cert, der, err
}

func newServerCA(host string, now time.Time) (keyPair, error) {
	key, err := newPrivateKey()
	if err != nil {
		return keyPair{}, err
	}
	serial, err := newSerial()
	if err != nil {
		return keyPair{}, err
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "qworkflows remote server CA"},
		NotBefore:             now.Add(-clockSkew),
		NotAfter:              now.Add(caValidity),
		IsCA:                  true,
		BasicConstraintsValid: true,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	applyNameConstraints(template, host)
	cert, der, err := createCertificate(template, template, &key.PublicKey, key)
	return keyPair{cert: cert, key: key, der: der}, err
}

func applyNameConstraints(template *x509.Certificate, host string) {
	template.PermittedDNSDomainsCritical = true
	ip := net.ParseIP(host)
	if ip == nil {
		template.PermittedDNSDomains = []string{host}
		template.ExcludedIPRanges = []*net.IPNet{
			{IP: net.IPv4zero.To4(), Mask: net.CIDRMask(0, ipv4Bits)},
			{IP: net.IPv6zero, Mask: net.CIDRMask(0, ipv6Bits)},
		}
		return
	}
	template.PermittedDNSDomains = []string{remoteDNSPlaceholder}
	template.PermittedIPRanges = []*net.IPNet{singleAddressNet(ip)}
}

func singleAddressNet(ip net.IP) *net.IPNet {
	if v4 := ip.To4(); v4 != nil {
		return &net.IPNet{IP: v4, Mask: net.CIDRMask(ipv4Bits, ipv4Bits)}
	}
	return &net.IPNet{IP: ip.To16(), Mask: net.CIDRMask(ipv6Bits, ipv6Bits)}
}

func newServerLeaf(ca keyPair, host string, now time.Time) (keyPair, error) {
	key, err := newPrivateKey()
	if err != nil {
		return keyPair{}, err
	}
	serial, err := newSerial()
	if err != nil {
		return keyPair{}, err
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: host},
		NotBefore:    now.Add(-clockSkew),
		NotAfter:     now.Add(serverLeafValidity),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if ip := net.ParseIP(host); ip != nil {
		template.IPAddresses = []net.IP{ip}
	} else {
		template.DNSNames = []string{host}
	}
	cert, der, err := createCertificate(template, ca.cert, &key.PublicKey, ca.key)
	return keyPair{cert: cert, key: key, der: der}, err
}

func newDeviceCA(now time.Time) (keyPair, error) {
	key, err := newPrivateKey()
	if err != nil {
		return keyPair{}, err
	}
	serial, err := newSerial()
	if err != nil {
		return keyPair{}, err
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "qworkflows remote device CA"},
		NotBefore:             now.Add(-clockSkew),
		NotAfter:              now.Add(caValidity),
		IsCA:                  true,
		BasicConstraintsValid: true,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	cert, der, err := createCertificate(template, template, &key.PublicKey, key)
	return keyPair{cert: cert, key: key, der: der}, err
}

func newDeviceLeaf(ca keyPair, name string, key *ecdsa.PrivateKey, now time.Time) (keyPair, error) {
	serial, err := newSerial()
	if err != nil {
		return keyPair{}, err
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: name},
		NotBefore:    now.Add(-clockSkew),
		NotAfter:     now.Add(deviceLeafValidity),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	cert, der, err := createCertificate(template, ca.cert, &key.PublicKey, ca.key)
	return keyPair{cert: cert, key: key, der: der}, err
}

func encodeCertPEM(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: pemTypeCert, Bytes: der})
}

func encodeKeyPEM(key *ecdsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: pemTypeEC, Bytes: der}), nil
}

func decodeKeyPEM(data []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(data)
	if block == nil || block.Type != pemTypeEC {
		return nil, fmt.Errorf("%w: key is not an EC private key", ErrStoreDamaged)
	}
	return x509.ParseECPrivateKey(block.Bytes)
}

func decodeCertPEM(data []byte) (*x509.Certificate, []byte, error) {
	block, _ := pem.Decode(data)
	if block == nil || block.Type != pemTypeCert {
		return nil, nil, fmt.Errorf("%w: certificate is not PEM", ErrStoreDamaged)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", ErrStoreDamaged, err)
	}
	return cert, block.Bytes, nil
}
