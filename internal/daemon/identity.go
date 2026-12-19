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
	"sort"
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

// PeerRecord describes one client certificate trusted by a Sonar host.
type PeerRecord struct {
	Fingerprint string `json:"fingerprint"`
	Name        string `json:"name"`
	Platform    string `json:"platform,omitempty"`
	PairedAt    int64  `json:"pairedAt,omitempty"`
	LastSeenAt  int64  `json:"lastSeenAt,omitempty"`
	TokenHash   string `json:"tokenHash,omitempty"`
}

func normalizePeerPlatform(raw string) string {
	p := strings.ToLower(strings.TrimSpace(raw))
	if len(p) > 32 {
		p = p[:32]
	}
	return p
}

// IsRelayPeer reports whether the peer was paired through Sonar Connect.
func (r PeerRecord) IsRelayPeer() bool {
	return strings.TrimSpace(r.TokenHash) != ""
}

// PeerTrustStore tracks paired client certificate fingerprints allowed to access this daemon.
type PeerTrustStore struct {
	mu      sync.RWMutex
	path    string
	trusted map[string]PeerRecord
}

func NewPeerTrustStore(path string) *PeerTrustStore {
	pts := &PeerTrustStore{
		path:    path,
		trusted: make(map[string]PeerRecord),
	}
	if path != "" {
		if data, err := os.ReadFile(path); err == nil {
			pts.load(data)
		}
	}
	return pts
}

func (p *PeerTrustStore) load(data []byte) {
	var records map[string]PeerRecord
	if err := json.Unmarshal(data, &records); err == nil {
		for fp, record := range records {
			fp = strings.ToLower(strings.TrimSpace(fp))
			if fp == "" {
				continue
			}
			record.Fingerprint = fp
			p.trusted[fp] = record
		}
		return
	}

	// Legacy files stored a fingerprint-to-name object.
	var legacy map[string]string
	if err := json.Unmarshal(data, &legacy); err != nil {
		return
	}
	for fp, name := range legacy {
		fp = strings.ToLower(strings.TrimSpace(fp))
		if fp == "" {
			continue
		}
		p.trusted[fp] = PeerRecord{Fingerprint: fp, Name: name}
	}
}

func (p *PeerTrustStore) IsTrusted(fingerprint string) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	_, ok := p.trusted[strings.ToLower(fingerprint)]
	return ok
}

func (p *PeerTrustStore) Trust(fingerprint, name string) error {
	now := time.Now().Unix()
	return p.TrustPeer(PeerRecord{
		Fingerprint: fingerprint,
		Name:        name,
		PairedAt:    now,
		LastSeenAt:  now,
	})
}

func (p *PeerTrustStore) TrustPeer(record PeerRecord) error {
	fp := strings.ToLower(strings.TrimSpace(record.Fingerprint))
	if fp == "" {
		return errors.New("peer fingerprint is required")
	}
	record.Fingerprint = fp
	record.Name = strings.TrimSpace(record.Name)
	record.Platform = normalizePeerPlatform(record.Platform)
	if record.Name == "" {
		record.Name = "peer-" + fp[:min(8, len(fp))]
	}
	if record.PairedAt == 0 {
		record.PairedAt = time.Now().Unix()
	}
	if record.LastSeenAt == 0 {
		record.LastSeenAt = record.PairedAt
	}

	p.mu.Lock()
	p.trusted[fp] = record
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

// Peers returns a stable snapshot ordered by pairing time and then name.
func (p *PeerTrustStore) Peers() []PeerRecord {
	p.mu.RLock()
	out := make([]PeerRecord, 0, len(p.trusted))
	for _, record := range p.trusted {
		out = append(out, record)
	}
	p.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].PairedAt != out[j].PairedAt {
			return out[i].PairedAt < out[j].PairedAt
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Fingerprint < out[j].Fingerprint
	})
	return out
}

// Peer returns one trusted peer by fingerprint.
func (p *PeerTrustStore) Peer(fingerprint string) (PeerRecord, bool) {
	p.mu.RLock()
	record, ok := p.trusted[strings.ToLower(strings.TrimSpace(fingerprint))]
	p.mu.RUnlock()
	return record, ok
}

// RevokePeer removes a trusted fingerprint and persists the result.
func (p *PeerTrustStore) RevokePeer(fingerprint string) error {
	p.mu.Lock()
	delete(p.trusted, strings.ToLower(strings.TrimSpace(fingerprint)))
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

// RevokeAll removes every trusted peer.
func (p *PeerTrustStore) RevokeAll() error {
	p.mu.Lock()
	p.trusted = make(map[string]PeerRecord)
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
