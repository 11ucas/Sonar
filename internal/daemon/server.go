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

	addr   string
	server *http.Server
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
	// Return ok=false to omit favorites (e.g., Android share or restricted hosts).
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

// Start binds an mTLS TLS 1.3 listener on listenAddr (e.g. "0.0.0.0:9842" or "127.0.0.1:0").
func (s *Server) Start(listenAddr string) error {
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return err
	}
	s.addr = ln.Addr().String()

	tlsCfg := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{s.identity.TLSCert},
		// Request client certificate without failing TLS handshake so /v1/pair can run before trust is established.
		// Every non-pairing route strictly enforces trusted client certificate verification in requirePeer().
		ClientAuth: tls.RequestClientCert,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/pair", s.handlePair)
	mux.HandleFunc("/v1/info", s.requirePeer(s.handleInfo))
	mux.HandleFunc("/v1/fs/list", s.requirePeer(s.handleListDir))
	mux.HandleFunc("/v1/fs/stat", s.requirePeer(s.handleStat))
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

	s.server = &http.Server{
		Handler:           mux,
		TLSConfig:         tlsCfg,
		ReadHeaderTimeout: 10 * time.Second,
	}

	tlsLn := tls.NewListener(ln, tlsCfg)
	if !s.localFS.Capabilities().AndroidShare && s.localFS.Capabilities().Writable {
		go s.CleanupStaleUploadSessions(7 * 24 * time.Hour)
	}
	go func() {
		_ = s.server.Serve(tlsLn)
	}()
	return nil
}

func (s *Server) Close() error {
	if s.server == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return s.server.Shutdown(ctx)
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
	if s.localFS.Capabilities().AndroidShare {
		return "", nil
	}
	if s.favoritesFn != nil {
		items, ok := s.favoritesFn()
		if !ok {
			return s.hostOS, nil
		}
		return s.hostOS, favorites.WrapOptional(items)
	}
	items := favorites.Resolve(s.localFS.HomeDir(), favorites.Snapshot{})
	return s.hostOS, favorites.WrapOptional(items)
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
