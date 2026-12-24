package daemon

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/nativeicon"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/store"
)

// PairRequest is sent by a client presenting a one-time 6-digit pairing code and its PEM certificate.
type PairRequest struct {
	Code       string `json:"code"`
	ClientName string `json:"clientName"`
	CertPEM    string `json:"certPem"`
	Platform   string `json:"platform,omitempty"`
}

// PairResponse returns daemon metadata and pinned certificate fingerprint after successful pairing.
type PairResponse struct {
	HostID           string                 `json:"hostId"`
	Name             string                 `json:"name"`
	HomeDir          string                 `json:"homeDir"`
	OS               string                 `json:"os,omitempty"`
	Favorites        *[]provider.Favorite   `json:"favorites,omitempty"`
	Fingerprint      string                 `json:"fingerprint"`
	RelayClientToken string                 `json:"relayClientToken,omitempty"`
	Capabilities     *provider.Capabilities `json:"capabilities,omitempty"`
}

// PairContext describes a client that has presented a valid one-time pairing code.
type PairContext struct {
	Code              string
	ClientFingerprint string
	ClientName        string
	ClientPlatform    string
	RemoteAddr        string
}

// PairResult lets an embedder register relay state before trust is committed.
type PairResult struct {
	RelayClientToken string
	ClientTokenHash  string
}

// PairHook runs after code validation but before the client certificate is trusted.
type PairHook func(context.Context, PairContext) (PairResult, error)

// InfoResponse describes a live daemon's capabilities and stats.
type InfoResponse struct {
	HostID       string                `json:"hostId"`
	Name         string                `json:"name"`
	HomeDir      string                `json:"homeDir"`
	OS           string                `json:"os,omitempty"`
	Favorites    *[]provider.Favorite  `json:"favorites,omitempty"`
	Fingerprint  string                `json:"fingerprint"`
	IndexedCount int                   `json:"indexedCount"`
	Capabilities provider.Capabilities `json:"capabilities"`
}

type pathOpReq struct {
	Path    string               `json:"path"`
	OldPath string               `json:"oldPath,omitempty"`
	NewPath string               `json:"newPath,omitempty"`
	SrcPath string               `json:"srcPath,omitempty"`
	DstPath string               `json:"dstPath,omitempty"`
	Tags    []provider.NativeTag `json:"tags,omitempty"`
}

// DirectCandidate is one LAN mTLS endpoint advertised by a Sonar Connect host.
type DirectCandidate struct {
	Address string `json:"address"`
	Port    int    `json:"port"`
}

// DirectInfo describes whether a host can accept direct LAN connections and
// which private addresses paired clients should try.
type DirectInfo struct {
	Version           int               `json:"version"`
	Available         bool              `json:"available"`
	Candidates        []DirectCandidate `json:"candidates,omitempty"`
	UnavailableReason string            `json:"unavailableReason,omitempty"`
}

const (
	ListenerLocal = "local"
	ListenerLAN   = "lan"
)

// PeerActivity records the latest authenticated request path for a paired client.
type PeerActivity struct {
	Fingerprint string
	Listener    string
	RemoteAddr  string
	LastSeenAt  time.Time
}

type listenerKindKey struct{}

// Server is the headless mTLS Sonar remote host daemon.
type Server struct {
	identity    *Identity
	trust       *PeerTrustStore
	localFS     provider.FileProvider
	store       *store.Store
	search      *search.Engine
	name        string
	hostOS      string
	favoritesFn func() ([]provider.Favorite, bool)
	fileIcon    func(path string, size int) ([]byte, error)

	mu           sync.Mutex
	pairMu       sync.Mutex
	pairCode     string
	pairExpAt    time.Time
	pairReusable bool
	pairHook     PairHook

	directInfoMu sync.RWMutex
	directInfo   func() DirectInfo

	peerMu         sync.Mutex
	peerActivities map[string]PeerActivity

	startMu  sync.Mutex
	servers  []*http.Server
	listener string
	addr     string
}

type Options struct {
	IdentityDir string
	DisplayName string
	OS          string // Optional OS override (defaults to runtime.GOOS for non-Android hosts).
	LocalFS     provider.FileProvider
	Store       *store.Store
	Search      *search.Engine
	PairHook    PairHook
	// Favorites optionally resolves the host's live sidebar favorites.
	// Return ok=false to omit favorites (e.g., restricted hosts).
	Favorites func() ([]provider.Favorite, bool)
	// FileIcon optionally overrides native OS icon loading (defaults to nativeicon.FileIcon).
	FileIcon func(path string, size int) ([]byte, error)
}

func NewServer(opts Options) (*Server, error) {
	if opts.LocalFS == nil || opts.Store == nil || opts.Search == nil {
		return nil, errors.New("daemon requires LocalFS, Store, and Search")
	}
	id, err := LoadOrCreateIdentity(opts.IdentityDir)
	if err != nil {
		return nil, err
	}
	name := opts.DisplayName
	if name == "" {
		name, _ = os.Hostname()
		if name == "" {
			name = "sonar-daemon"
		}
	}
	trustPath := ""
	if opts.IdentityDir != "" {
		trustPath = opts.IdentityDir + "/trusted_peers.json"
	}
	hostOS := strings.TrimSpace(opts.OS)
	if hostOS == "" && !opts.LocalFS.Capabilities().AndroidShare {
		hostOS = runtime.GOOS
	}
	fileIcon := opts.FileIcon
	if fileIcon == nil {
		fileIcon = nativeicon.FileIcon
	}
	return &Server{
		identity:    id,
		trust:       NewPeerTrustStore(trustPath),
		localFS:     opts.LocalFS,
		store:       opts.Store,
		search:      opts.Search,
		name:        name,
		hostOS:      hostOS,
		favoritesFn: opts.Favorites,
		fileIcon:    fileIcon,
		pairHook:    opts.PairHook,
	}, nil
}

func (s *Server) Identity() *Identity         { return s.identity }
func (s *Server) Addr() string                { return s.addr }
func (s *Server) TrustStore() *PeerTrustStore { return s.trust }

// GeneratePairingCode creates a single-use 6-digit pairing code valid for ttl.
func (s *Server) GeneratePairingCode(ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	s.mu.Lock()
	s.pairCode = code
	s.pairExpAt = time.Now().Add(ttl)
	s.pairReusable = false
	s.mu.Unlock()
	return code, nil
}

// SetPairingCode installs a caller-generated single-use code valid for ttl.
func (s *Server) SetPairingCode(code string, ttl time.Duration) {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	s.mu.Lock()
	s.pairCode = strings.TrimSpace(code)
	s.pairExpAt = time.Now().Add(ttl)
	s.pairReusable = false
	s.mu.Unlock()
}

// SetReusablePairingCode installs a Sonar Connect invite secret that stays
// valid across multiple pairings until replaced or cleared.
func (s *Server) SetReusablePairingCode(code string) {
	s.mu.Lock()
	s.pairCode = strings.TrimSpace(code)
	s.pairExpAt = time.Time{}
	s.pairReusable = true
	s.mu.Unlock()
}

// ClearPairingCode invalidates any active direct or Sonar Connect invitation.
func (s *Server) ClearPairingCode() {
	s.mu.Lock()
	s.pairCode = ""
	s.pairExpAt = time.Time{}
	s.pairReusable = false
	s.mu.Unlock()
}

// SetDirectInfoProvider installs the callback used by /v1/direct. It is only
// served to already-paired clients over mTLS.
func (s *Server) SetDirectInfoProvider(fn func() DirectInfo) {
	s.directInfoMu.Lock()
	s.directInfo = fn
	s.directInfoMu.Unlock()
}

// PeerActivities returns the latest authenticated request source per paired client.
func (s *Server) PeerActivities() []PeerActivity {
	s.peerMu.Lock()
	defer s.peerMu.Unlock()
	out := make([]PeerActivity, 0, len(s.peerActivities))
	for _, activity := range s.peerActivities {
		out = append(out, activity)
	}
	return out
}

func (s *Server) tlsConfig() *tls.Config {
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{s.identity.TLSCert},
		// Request client certificate without failing TLS handshake so /v1/pair can run before trust is established.
		// Every non-pairing route strictly enforces trusted client certificate verification in requirePeer().
		ClientAuth: tls.RequestClientCert,
	}
}

func (s *Server) newMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/pair", s.handlePair)
	mux.HandleFunc("/v1/direct", s.requirePeer(s.handleDirect))
	mux.HandleFunc("/v1/info", s.requirePeer(s.handleInfo))
	mux.HandleFunc("/v1/fs/list", s.requirePeer(s.handleListDir))
	mux.HandleFunc("/v1/fs/stat", s.requirePeer(s.handleStat))
	mux.HandleFunc("GET /v1/fs/hash", s.requirePeer(s.handleHash))
	mux.HandleFunc("/v1/fs/tags", s.requirePeer(s.handleNativeTags))
	mux.HandleFunc("GET /v1/fs/icon", s.requirePeer(s.handleFileIcon))
	mux.HandleFunc("/v1/fs/read", s.requirePeer(s.handleRead))
	mux.HandleFunc("/v1/fs/write", s.requirePeer(s.handleWrite))
	mux.HandleFunc("/v1/fs/mkdir", s.requirePeer(s.handleMkdir))
	mux.HandleFunc("/v1/fs/rename", s.requirePeer(s.handleRename))
	mux.HandleFunc("/v1/fs/copy", s.requirePeer(s.handleCopy))
	mux.HandleFunc("/v1/fs/trash", s.requirePeer(s.handleTrash))
	mux.HandleFunc("/v1/fs/delete", s.requirePeer(s.handleDelete))
	if !s.localFS.Capabilities().AndroidShare && s.localFS.Capabilities().Writable {
		mux.HandleFunc("POST /v1/fs/upload/init", s.requirePeer(s.handleUploadInit))
		mux.HandleFunc("PATCH /v1/fs/upload/chunk", s.requirePeer(s.handleUploadChunk))
		mux.HandleFunc("POST /v1/fs/upload/commit", s.requirePeer(s.handleUploadCommit))
		mux.HandleFunc("DELETE /v1/fs/upload/abort", s.requirePeer(s.handleUploadAbort))
		mux.HandleFunc("POST /v1/fs/archive/pack", s.requirePeer(s.handleArchivePack))
		mux.HandleFunc("POST /v1/fs/archive/extract", s.requirePeer(s.handleArchiveExtract))
		mux.HandleFunc("POST /v1/fs/archive/remove", s.requirePeer(s.handleArchiveRemove))
	}
	if s.localFS.Capabilities().SafeMutations {
		mux.HandleFunc("POST /v1/fs/create", s.requirePeer(s.handleCreateFile))
		mux.HandleFunc("POST /v1/fs/mkdir-single", s.requirePeer(s.handleSafePathOperation))
		mux.HandleFunc("POST /v1/fs/rename-exclusive", s.requirePeer(s.handleSafePathOperation))
		mux.HandleFunc("POST /v1/fs/remove-single", s.requirePeer(s.handleSafePathOperation))
	}
	mux.HandleFunc("GET /v1/system-search", s.requirePeer(s.handleSystemSearch))
	mux.HandleFunc("GET /v1/search", s.requirePeer(retiredSearch))
	mux.HandleFunc("GET /v1/snapshot", s.requirePeer(retiredSearch))
	return mux
}

func (s *Server) serveListener(ln net.Listener, kind string) error {
	tlsCfg := s.tlsConfig()
	mux := s.newMux()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), listenerKindKey{}, kind)
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
	server := &http.Server{
		Handler:           handler,
		TLSConfig:         tlsCfg,
		ReadHeaderTimeout: 10 * time.Second,
	}
	s.startMu.Lock()
	s.servers = append(s.servers, server)
	s.startMu.Unlock()
	tlsLn := tls.NewListener(ln, tlsCfg)
	go func() {
		_ = server.Serve(tlsLn)
	}()
	return nil
}

// Start binds the primary mTLS TLS 1.3 listener on listenAddr (e.g. "0.0.0.0:9842" or "127.0.0.1:0").
func (s *Server) Start(listenAddr string) error {
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return err
	}
	s.addr = ln.Addr().String()
	s.listener = ListenerLocal
	if !s.localFS.Capabilities().AndroidShare && s.localFS.Capabilities().Writable {
		go s.CleanupStaleUploadSessions(7 * 24 * time.Hour)
	}
	return s.serveListener(ln, ListenerLocal)
}

// AddLANListener binds an additional LAN-facing mTLS listener that shares the
// same identity, trust store, pairing state and upload sessions as Start.
func (s *Server) AddLANListener(listenAddr string) (string, error) {
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return "", err
	}
	if err := s.serveListener(ln, ListenerLAN); err != nil {
		_ = ln.Close()
		return "", err
	}
	return ln.Addr().String(), nil
}

func (s *Server) Close() error {
	s.startMu.Lock()
	servers := append([]*http.Server(nil), s.servers...)
	s.servers = nil
	s.startMu.Unlock()
	if len(servers) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var firstErr error
	for _, server := range servers {
		if err := server.Shutdown(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (s *Server) handleDirect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.directInfoMu.RLock()
	provider := s.directInfo
	s.directInfoMu.RUnlock()
	info := DirectInfo{Version: 1, Available: false, UnavailableReason: "disabled"}
	if provider != nil {
		info = provider()
		if info.Version == 0 {
			info.Version = 1
		}
	}
	if info.Candidates == nil {
		info.Candidates = []DirectCandidate{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(info)
}

func (s *Server) requirePeer(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
			http.Error(w, "mTLS client certificate required", http.StatusUnauthorized)
			return
		}
		fp := CertFingerprint(r.TLS.PeerCertificates[0].Raw)
		if !s.trust.IsTrusted(fp) {
			http.Error(w, "untrusted peer certificate", http.StatusForbidden)
			return
		}
		kind, _ := r.Context().Value(listenerKindKey{}).(string)
		if kind == "" {
			kind = ListenerLocal
		}
		s.peerMu.Lock()
		if s.peerActivities == nil {
			s.peerActivities = make(map[string]PeerActivity)
		}
		s.peerActivities[fp] = PeerActivity{
			Fingerprint: fp,
			Listener:    kind,
			RemoteAddr:  r.RemoteAddr,
			LastSeenAt:  time.Now(),
		}
		s.peerMu.Unlock()
		next(w, r)
	}
}

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	s.pairMu.Lock()
	defer s.pairMu.Unlock()

	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req PairRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	activeCode := s.pairCode
	exp := s.pairExpAt
	reusable := s.pairReusable
	valid := activeCode != "" && (exp.IsZero() || time.Now().Before(exp)) &&
		subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.Code)), []byte(activeCode)) == 1
	s.mu.Unlock()

	if !valid {
		http.Error(w, "invalid or expired pairing code", http.StatusForbidden)
		return
	}

	var clientFP string
	if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
		clientFP = CertFingerprint(r.TLS.PeerCertificates[0].Raw)
	} else if req.CertPEM != "" {
		fp, err := ParseCertFingerprint([]byte(req.CertPEM))
		if err != nil {
			http.Error(w, "invalid client certificate PEM", http.StatusBadRequest)
			return
		}
		clientFP = fp
	} else {
		http.Error(w, "client certificate missing", http.StatusBadRequest)
		return
	}

	peerName := strings.TrimSpace(req.ClientName)
	if peerName == "" {
		peerName = "peer-" + clientFP[:8]
	}

	pairResult := PairResult{}
	if s.pairHook != nil {
		result, hookErr := s.pairHook(r.Context(), PairContext{
			Code:              strings.TrimSpace(req.Code),
			ClientFingerprint: clientFP,
			ClientName:        peerName,
			ClientPlatform:    normalizePeerPlatform(req.Platform),
			RemoteAddr:        r.RemoteAddr,
		})
		if hookErr != nil {
			http.Error(w, hookErr.Error(), http.StatusForbidden)
			return
		}
		pairResult = result
	}

	now := time.Now().Unix()
	if err := s.trust.TrustPeer(PeerRecord{
		Fingerprint: clientFP,
		Name:        peerName,
		PairedAt:    now,
		LastSeenAt:  now,
		TokenHash:   pairResult.ClientTokenHash,
		Platform:    normalizePeerPlatform(req.Platform),
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.mu.Lock()
	if s.pairCode == activeCode && !reusable {
		s.pairCode = ""
		s.pairReusable = false
	}
	s.mu.Unlock()

	capabilities := s.capabilities()
	hostOS, favs := s.hostOSAndFavorites()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(PairResponse{
		HostID:           s.identity.ShortID,
		Name:             s.name,
		HomeDir:          s.localFS.HomeDir(),
		OS:               hostOS,
		Favorites:        favs,
		Fingerprint:      s.identity.Fingerprint,
		RelayClientToken: pairResult.RelayClientToken,
		Capabilities:     &capabilities,
	})
}

func (s *Server) handleFileIcon(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		http.Error(w, "path is required", http.StatusBadRequest)
		return
	}
	size, err := strconv.Atoi(r.URL.Query().Get("size"))
	if err != nil || size <= 0 {
		size = 128
	}
	if size > 256 {
		size = 256
	}
	if s.fileIcon == nil {
		http.Error(w, "file icons are unavailable", http.StatusNotFound)
		return
	}
	png, err := s.fileIcon(path, size)
	if err != nil || len(png) == 0 {
		http.Error(w, "icon unavailable", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(png)))
	_, _ = w.Write(png)
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	hostOS, favs := s.hostOSAndFavorites()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(InfoResponse{
		HostID:       s.identity.ShortID,
		Name:         s.name,
		HomeDir:      s.localFS.HomeDir(),
		OS:           hostOS,
		Favorites:    favs,
		Fingerprint:  s.identity.Fingerprint,
		Capabilities: s.capabilities(),
	})
}

func (s *Server) hostOSAndFavorites() (string, *[]provider.Favorite) {
	hostOS := s.hostOS
	if s.localFS.Capabilities().AndroidShare {
		hostOS = ""
	}
	if s.favoritesFn != nil {
		items, ok := s.favoritesFn()
		if !ok {
			return hostOS, nil
		}
		return hostOS, favorites.WrapOptional(items)
	}
	if s.localFS.Capabilities().AndroidShare {
		return hostOS, nil
	}
	items := favorites.Resolve(s.localFS.HomeDir(), favorites.Snapshot{})
	return hostOS, favorites.WrapOptional(items)
}

func (s *Server) handleListDir(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("path")
	if dir == "" {
		dir = s.localFS.HomeDir()
	}
	entries, err := s.localFS.ListDir(r.Context(), dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	for i := range entries {
		entries[i].HostID = provider.HostID(s.identity.ShortID)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(entries)
}

func (s *Server) handleStat(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	ent, err := s.localFS.Stat(r.Context(), p)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	ent.HostID = provider.HostID(s.identity.ShortID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ent)
}

func (s *Server) handleHash(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimSpace(r.URL.Query().Get("path"))
	if p == "" {
		http.Error(w, "path is required", http.StatusBadRequest)
		return
	}
	hasher, ok := s.localFS.(provider.Hasher)
	if !ok {
		http.Error(w, "content hashing is not supported on this host", http.StatusNotImplemented)
		return
	}
	res, err := hasher.Hash(r.Context(), p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

func (s *Server) handleNativeTags(w http.ResponseWriter, r *http.Request) {
	if !s.localFS.Capabilities().NativeTags {
		http.Error(w, "native tags are not supported on this host", http.StatusNotImplemented)
		return
	}
	tagsFS, ok := s.localFS.(provider.NativeTagProvider)
	if !ok {
		http.Error(w, "native tags are not supported on this host", http.StatusNotImplemented)
		return
	}
	switch r.Method {
	case http.MethodGet:
		p := r.URL.Query().Get("path")
		if p == "" {
			http.Error(w, "path is required", http.StatusBadRequest)
			return
		}
		tags, err := tagsFS.ReadNativeTags(r.Context(), p)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if tags == nil {
			tags = []provider.NativeTag{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(tags)
	case http.MethodPost:
		var req pathOpReq
		// JSON escaping can expand a valid 64 KiB tag payload; keep a bounded
		// but sufficient envelope for the maximum encodable tag set.
		if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if req.Path == "" {
			http.Error(w, "path is required", http.StatusBadRequest)
			return
		}
		if err := tagsFS.WriteNativeTags(r.Context(), req.Path, req.Tags); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.afterNativeTagsChanged(r.Context(), req.Path, req.Tags)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) afterNativeTagsChanged(ctx context.Context, path string, tags []provider.NativeTag) {
	ent, err := s.localFS.Stat(ctx, path)
	if err != nil {
		return
	}
	_, _ = s.store.SyncNativeTags(ctx, string(provider.LocalHostID), []store.FileRecord{{
		Path: path, Name: filepath.Base(path), IsDir: ent.IsDir, Size: ent.Size,
		NativeTags: tags, NativeTagsKnown: true,
	}})
}

func (s *Server) handleRead(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	var rng provider.ReadRange
	rangeHdr := r.Header.Get("Range")
	hasRange := false
	var start int64
	end := int64(-1)
	if strings.HasPrefix(rangeHdr, "bytes=") {
		parts := strings.SplitN(strings.TrimPrefix(rangeHdr, "bytes="), "-", 2)
		if len(parts) == 2 {
			if st, err := strconv.ParseInt(parts[0], 10, 64); err == nil && st >= 0 {
				start = st
				hasRange = true
				rng.Offset = start
				if parts[1] != "" {
					if en, err := strconv.ParseInt(parts[1], 10, 64); err == nil && en >= start {
						end = en
						rng.Length = end - start + 1
					}
				}
			}
		}
	}

	rc, totalSize, err := s.localFS.OpenRead(r.Context(), p, rng)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	defer rc.Close()

	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("X-Sonar-Total-Size", strconv.FormatInt(totalSize, 10))

	if hasRange && totalSize > 0 {
		if start >= totalSize {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", totalSize))
			http.Error(w, "range not satisfiable", http.StatusRequestedRangeNotSatisfiable)
			return
		}
		if end < 0 || end >= totalSize {
			end = totalSize - 1
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, totalSize))
		w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = io.CopyN(w, rc, end-start+1)
		return
	}
	if totalSize >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(totalSize, 10))
	}
	_, _ = io.Copy(w, rc)
}

func (s *Server) handleWrite(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := r.URL.Query().Get("path")
	var expectedMod time.Time
	if msStr := r.Header.Get("X-Sonar-Expected-Mtime"); msStr != "" {
		if ms, err := strconv.ParseInt(msStr, 10, 64); err == nil && ms > 0 {
			expectedMod = time.UnixMilli(ms)
		}
	}
	if err := s.localFS.WriteFile(r.Context(), p, r.Body, expectedMod); err != nil {
		if errors.Is(err, provider.ErrConflict) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMkdir(w http.ResponseWriter, r *http.Request) {
	var req pathOpReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.localFS.Mkdir(r.Context(), req.Path); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRename(w http.ResponseWriter, r *http.Request) {
	var req pathOpReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.localFS.Rename(r.Context(), req.OldPath, req.NewPath); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCopy(w http.ResponseWriter, r *http.Request) {
	var req pathOpReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.localFS.Copy(r.Context(), req.SrcPath, req.DstPath); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTrash(w http.ResponseWriter, r *http.Request) {
	var req pathOpReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	trashed, err := s.localFS.MoveToTrash(r.Context(), req.Path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"trashedPath": trashed})
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	var req pathOpReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.localFS.DeletePermanent(r.Context(), req.Path); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) capabilities() provider.Capabilities {
	caps := s.localFS.Capabilities()
	_, caps.Hash = s.localFS.(provider.Hasher)
	caps.SystemSearch = !caps.AndroidShare && s.search.HasSystemSearch()
	if !caps.AndroidShare && caps.Writable {
		caps.ResumableUpload = true
		caps.ArchiveTransfer = true
	}
	return caps
}

func (s *Server) handleSystemSearch(w http.ResponseWriter, r *http.Request) {
	if !s.capabilities().SystemSearch {
		http.Error(w, "System search unavailable on this device", http.StatusNotImplemented)
		return
	}
	q := r.URL.Query().Get("q")
	if len(q) > 4096 || strings.ContainsRune(q, 0) {
		http.Error(w, "Invalid search query", http.StatusBadRequest)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	result := s.search.QuerySystem(r.Context(), q, limit)
	for i := range result.Hits {
		result.Hits[i].HostID = provider.HostID(s.identity.ShortID)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func retiredSearch(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "This search endpoint has been retired; update Sonar on both devices", http.StatusGone)
}
