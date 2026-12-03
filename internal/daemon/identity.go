package daemon

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Identity holds this device's persistent Ed25519 mTLS certificate, key, and SHA-256 fingerprint.
type Identity struct {
	TLSCert     tls.Certificate
	CertPEM     []byte
	Fingerprint string // lowercase hex SHA-256 of raw DER certificate
	ShortID     string // first 12 hex chars used as default HostID
}

// LoadOrCreateIdentity loads a persistent device certificate from dir, creating one if absent.
func LoadOrCreateIdentity(dir string) (*Identity, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	certPath := filepath.Join(dir, "device.crt")
	keyPath := filepath.Join(dir, "device.key")

	certPEM, errC := os.ReadFile(certPath)
	keyPEM, errK := os.ReadFile(keyPath)
	if errC != nil || errK != nil {
		var err error
		certPEM, keyPEM, err = generateSelfSignedEd25519()
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
			return nil, err
		}
		if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
			return nil, err
		}
	}

	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	if len(tlsCert.Certificate) == 0 {
		return nil, errors.New("empty certificate chain")
	}
	fp := CertFingerprint(tlsCert.Certificate[0])
	return &Identity{
		TLSCert:     tlsCert,
		CertPEM:     certPEM,
		Fingerprint: fp,
		ShortID:     fp[:12],
	}, nil
}

// CertFingerprint returns the lowercase hex SHA-256 digest of a raw DER X.509 certificate.
func CertFingerprint(rawDER []byte) string {
	sum := sha256.Sum256(rawDER)
	return hex.EncodeToString(sum[:])
}

// ParseCertFingerprint extracts the SHA-256 fingerprint from a PEM-encoded certificate.
func ParseCertFingerprint(certPEM []byte) (string, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return "", errors.New("invalid PEM certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return "", err
	}
	return CertFingerprint(cert.Raw), nil
}

func generateSelfSignedEd25519() (certPEM, keyPEM []byte, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, nil, err
	}
	host, _ := os.Hostname()
	if host == "" {
		host = "sonar-node"
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "sonar-" + host,
			Organization: []string{"Sonar Peer"},
		},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost", host},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, pub, priv)
	if err != nil {
		return nil, nil, err
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, nil, err
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})
	return certPEM, keyPEM, nil
}

// PeerTrustStore tracks paired client certificate fingerprints allowed to access this daemon.
type PeerTrustStore struct {
	mu      sync.RWMutex
	path    string
	trusted map[string]string // fingerprint -> peer display name
}

func NewPeerTrustStore(path string) *PeerTrustStore {
	pts := &PeerTrustStore{
		path:    path,
		trusted: make(map[string]string),
	}
	if path != "" {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &pts.trusted)
		}
	}
	return pts
}

func (p *PeerTrustStore) IsTrusted(fingerprint string) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	_, ok := p.trusted[strings.ToLower(fingerprint)]
	return ok
}

func (p *PeerTrustStore) Trust(fingerprint, name string) error {
	p.mu.Lock()
	p.trusted[strings.ToLower(fingerprint)] = name
	var data []byte
	var err error
	if p.path != "" {
		data, err = json.MarshalIndent(p.trusted, "", "  ")
	}
	path := p.path
	p.mu.Unlock()

	if err != nil || path == "" {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// VerifyPinnedCert returns a tls.Config VerifyPeerCertificate hook that pins a specific SHA-256 fingerprint.
func VerifyPinnedCert(expectedFingerprint string) func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
	want := strings.ToLower(strings.TrimSpace(expectedFingerprint))
	return func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
		if len(rawCerts) == 0 {
			return errors.New("peer presented no TLS certificate")
		}
		got := CertFingerprint(rawCerts[0])
		if want != "" && got != want {
			return fmt.Errorf("certificate fingerprint mismatch: got %s, want %s", got[:12], want[:12])
		}
		return nil
	}
}
