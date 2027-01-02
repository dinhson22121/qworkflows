package infrastructure

import (
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

const (
	passwordLength   = 20
	passwordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789"
	serverCAFileName = "qworkflows-server-ca.crt"
	uuidHexLength    = 32
)

func (a *Authority) IssueDevice(id, name string, kind domain.Kind) (domain.Download, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !isPrepared(a) {
		return domain.Download{}, errNotPrepared
	}
	key, err := newPrivateKey()
	if err != nil {
		return domain.Download{}, err
	}
	leaf, err := newDeviceLeaf(a.deviceCA, name, key, a.clock())
	if err != nil {
		return domain.Download{}, err
	}
	password, err := newPassword()
	if err != nil {
		return domain.Download{}, err
	}
	identity, err := encodeIdentity(kind, key, leaf.cert, a.deviceCA.cert, password)
	if err != nil {
		return domain.Download{}, err
	}
	pkg, err := packageFor(id, name, kind, identity, a.serverCA.der, password)
	pkg.Fingerprint = domain.Fingerprint(leaf.der)
	return pkg, err
}

func encodeIdentity(kind domain.Kind, key any, leaf, deviceCA *x509.Certificate, password string) ([]byte, error) {
	encoder := pkcs12.LegacyDES
	if kind == domain.KindWindows {
		encoder = pkcs12.Modern2023
	}
	data, err := encoder.Encode(key, leaf, []*x509.Certificate{deviceCA}, password)
	if err != nil {
		return nil, fmt.Errorf("encode pkcs12: %w", err)
	}
	return data, nil
}

func packageFor(id, name string, kind domain.Kind, identity, serverCA []byte, password string) (domain.Download, error) {
	serverFile := domain.File{Name: serverCAFileName, Content: serverCA}
	switch kind {
	case domain.KindWindows:
		return domain.Download{Password: password, Files: []domain.File{{Name: "qworkflows-" + id + ".pfx", Content: identity}, serverFile}}, nil
	case domain.KindIPhone:
		profile, err := buildProfile(id, name, serverCA, identity)
		if err != nil {
			return domain.Download{}, err
		}
		return domain.Download{Password: password, Files: []domain.File{{Name: "qworkflows-" + id + ".mobileconfig", Content: profile}, serverFile}}, nil
	case domain.KindOther:
		return domain.Download{Password: password, Files: []domain.File{{Name: "qworkflows-" + id + ".p12", Content: identity}, serverFile}}, nil
	}
	return domain.Download{}, domain.ErrInvalidKind
}

func newPassword() (string, error) {
	out := make([]byte, passwordLength)
	for i := range out {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(passwordAlphabet))))
		if err != nil {
			return "", err
		}
		out[i] = passwordAlphabet[n.Int64()]
	}
	return string(out), nil
}

func newUUID() (string, error) {
	raw := make([]byte, uuidHexLength/2)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80
	h := strings.ToUpper(hex.EncodeToString(raw))
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32], nil
}

func buildProfile(id, name string, serverCA, identity []byte) ([]byte, error) {
	rootUUID, err := newUUID()
	if err != nil {
		return nil, err
	}
	identityUUID, err := newUUID()
	if err != nil {
		return nil, err
	}
	profileUUID, err := newUUID()
	if err != nil {
		return nil, err
	}
	payloads := []plistDict{
		payloadDict("com.apple.security.root", "com.qworkflows.remote."+id+".root", rootUUID, "qworkflows remote server CA", "qworkflows-server-ca.crt", serverCA),
		payloadDict("com.apple.security.pkcs12", "com.qworkflows.remote."+id+".identity", identityUUID, "qworkflows remote device "+name, "qworkflows-"+id+".p12", identity),
	}
	return renderProfile(id, profileUUID, payloads), nil
}

func payloadDict(payloadType, identifier, uuid, display, fileName string, content []byte) plistDict {
	return plistDict{
		{"PayloadType", payloadType},
		{"PayloadVersion", 1},
		{"PayloadIdentifier", identifier},
		{"PayloadUUID", uuid},
		{"PayloadDisplayName", display},
		{"PayloadCertificateFileName", fileName},
		{"PayloadContent", plistData(content)},
	}
}

func renderProfile(id, profileUUID string, payloads []plistDict) []byte {
	var out strings.Builder
	out.WriteString(xmlHeader)
	out.WriteString("<plist version=\"1.0\">")
	plistDict{
		{"PayloadContent", payloads},
		{"PayloadDisplayName", "qworkflows remote access " + id},
		{"PayloadIdentifier", "com.qworkflows.remote." + id},
		{"PayloadType", "Configuration"},
		{"PayloadUUID", profileUUID},
		{"PayloadVersion", 1},
	}.writeTo(&out)
	out.WriteString("</plist>\n")
	return []byte(out.String())
}
