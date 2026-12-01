package openvpn

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	pkiCertValidity = 3650 * 24 * time.Hour
	staticKeyHeader = "-----BEGIN OpenVPN Static key V1-----"
	staticKeyFooter = "-----END OpenVPN Static key V1-----"
)

type pkiPaths struct {
	Dir       string
	CACert    string
	CAKey     string
	ServerCrt string
	ServerKey string
	TLSCrypt  string
}

func (p pkiPaths) complete() bool {
	for _, path := range []string{p.CACert, p.CAKey, p.ServerCrt, p.ServerKey, p.TLSCrypt} {
		if info, err := os.Stat(path); err != nil || info.Size() == 0 {
			return false
		}
	}
	return true
}

func ensurePKI(dir string) (pkiPaths, error) {
	paths := pkiPaths{
		Dir:       dir,
		CACert:    filepath.Join(dir, "ca.crt"),
		CAKey:     filepath.Join(dir, "ca.key"),
		ServerCrt: filepath.Join(dir, "server.crt"),
		ServerKey: filepath.Join(dir, "server.key"),
		TLSCrypt:  filepath.Join(dir, "ta.key"),
	}
	if paths.complete() {
		return paths, nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return paths, err
	}
	if err := writeStaticKey(paths.TLSCrypt); err != nil {
		return paths, err
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return paths, err
	}
	now := time.Now().Add(-time.Hour)
	caTemplate := &x509.Certificate{
		SerialNumber:          randomSerial(),
		Subject:               pkix.Name{CommonName: "x-ui OpenVPN CA", Organization: []string{"x-ui"}},
		NotBefore:             now,
		NotAfter:              now.Add(pkiCertValidity),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		return paths, err
	}
	if err := writePEM(paths.CACert, "CERTIFICATE", caDER); err != nil {
		return paths, err
	}
	caKeyDER, err := x509.MarshalECPrivateKey(caKey)
	if err != nil {
		return paths, err
	}
	if err := writePEM(paths.CAKey, "EC PRIVATE KEY", caKeyDER); err != nil {
		return paths, err
	}
	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return paths, err
	}
	serverTemplate := &x509.Certificate{
		SerialNumber: randomSerial(),
		Subject:      pkix.Name{CommonName: "server", Organization: []string{"x-ui"}},
		NotBefore:    now,
		NotAfter:     now.Add(pkiCertValidity),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	serverDER, err := x509.CreateCertificate(rand.Reader, serverTemplate, caTemplate, &serverKey.PublicKey, caKey)
	if err != nil {
		return paths, err
	}
	if err := writePEM(paths.ServerCrt, "CERTIFICATE", serverDER); err != nil {
		return paths, err
	}
	serverKeyDER, err := x509.MarshalECPrivateKey(serverKey)
	if err != nil {
		return paths, err
	}
	if err := writePEM(paths.ServerKey, "EC PRIVATE KEY", serverKeyDER); err != nil {
		return paths, err
	}
	return paths, nil
}

func randomSerial() *big.Int {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	value, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return big.NewInt(time.Now().UnixNano())
	}
	return value
}

func writePEM(path, blockType string, der []byte) error {
	block := pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der})
	return os.WriteFile(path, block, 0o600)
}

func writeStaticKey(path string) error {
	raw := make([]byte, 256)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	encoded := hex.EncodeToString(raw)
	var b strings.Builder
	b.WriteString("#\n# 2048 bit OpenVPN static key\n#\n")
	b.WriteString(staticKeyHeader)
	b.WriteString("\n")
	for i := 0; i < len(encoded); i += 32 {
		b.WriteString(encoded[i : i+32])
		b.WriteString("\n")
	}
	b.WriteString(staticKeyFooter)
	b.WriteString("\n")
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

func (p pkiPaths) caPEM() string {
	data, err := os.ReadFile(p.CACert)
	if err != nil {
		return ""
	}
	return inlineBlock(string(data), "ca")
}

func (p pkiPaths) tlsCryptPEM() string {
	data, err := os.ReadFile(p.TLSCrypt)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	var body []string
	capturing := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "-----BEGIN"):
			capturing = true
			continue
		case strings.HasPrefix(trimmed, "-----END"):
			capturing = false
			continue
		case capturing && trimmed != "":
			body = append(body, trimmed)
		}
	}
	if len(body) == 0 {
		return ""
	}
	return "<tls-crypt>\n" + staticKeyHeader + "\n" + strings.Join(body, "\n") + "\n" + staticKeyFooter + "\n</tls-crypt>\n"
}

func inlineBlock(pemData, tag string) string {
	trimmed := strings.TrimSpace(pemData)
	if trimmed == "" {
		return ""
	}
	return fmt.Sprintf("<%s>\n%s\n</%s>\n", tag, trimmed, tag)
}
