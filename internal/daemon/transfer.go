package daemon

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/transfer"
)

// UploadInitRequest starts or resumes a chunked upload session on the daemon.
type UploadInitRequest struct {
	SessionID  string `json:"sessionId,omitempty"`
	TargetPath string `json:"targetPath"`
	TotalSize  int64  `json:"totalSize"`
	Mode       uint32 `json:"mode,omitempty"`
	ModTimeNs  int64  `json:"modTimeNs,omitempty"`
}

// UploadInitResponse returns the session ID and current durable offset on disk.
type UploadInitResponse struct {
	SessionID string `json:"sessionId"`
	Offset    int64  `json:"offset"`
}

// UploadCommitRequest finalizes a staged upload session into TargetPath.
type UploadCommitRequest struct {
	SessionID  string `json:"sessionId"`
	TargetPath string `json:"targetPath"`
	Overwrite  bool   `json:"overwrite"`
	Mode       uint32 `json:"mode,omitempty"`
	ModTimeNs  int64  `json:"modTimeNs,omitempty"`
}

// ArchivePackRequest packs relPaths inside BaseDir into ArchivePath (.tar.gz).
type ArchivePackRequest struct {
	BaseDir     string   `json:"baseDir"`
	RelPaths    []string `json:"relPaths"`
	ArchivePath string   `json:"archivePath"`
}

// ArchivePackResponse reports the created archive path and size.
type ArchivePackResponse struct {
	ArchivePath string `json:"archivePath"`
	Size        int64  `json:"size"`
}

// ArchiveExtractRequest safely extracts ArchivePath into DestDir.
type ArchiveExtractRequest struct {
	ArchivePath string `json:"archivePath"`
	DestDir     string `json:"destDir"`
}

// ArchiveRemoveRequest deletes a temporary .sonar-pkg-* archive file.
type ArchiveRemoveRequest struct {
	ArchivePath string `json:"archivePath"`
}

func (s *Server) uploadStagingDir() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "sonar", "daemon-uploads")
	_ = os.MkdirAll(dir, 0o700)
	return dir
}

func (s *Server) uploadStagePath(sessionID string) (string, error) {
	if sessionID == "" || strings.ContainsAny(sessionID, `/\.`) || len(sessionID) > 64 {
		return "", errors.New("invalid upload session ID")
	}
	return filepath.Join(s.uploadStagingDir(), sessionID+".part"), nil
}

// CleanupStaleUploadSessions deletes orphaned daemon staging files older than ttl.
func (s *Server) CleanupStaleUploadSessions(ttl time.Duration) {
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	cutoff := time.Now().Add(-ttl)
	dir := s.uploadStagingDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, ent := range entries {
		info, err := ent.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.RemoveAll(filepath.Join(dir, ent.Name()))
		}
	}
}

func (s *Server) handleUploadInit(w http.ResponseWriter, r *http.Request) {
	var req UploadInitRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.TargetPath == "" {
		http.Error(w, "targetPath is required", http.StatusBadRequest)
		return
	}

	sid := req.SessionID
	if sid == "" {
		var b [12]byte
		_, _ = rand.Read(b[:])
		sid = hex.EncodeToString(b[:])
	}
	stagePath, err := s.uploadStagePath(sid)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var offset int64
	if info, err := os.Stat(stagePath); err == nil {
		offset = info.Size()
		if req.TotalSize > 0 && offset > req.TotalSize {
			_ = os.Remove(stagePath)
			offset = 0
		}
	} else {
		f, err := os.OpenFile(stagePath, os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_ = f.Close()
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(UploadInitResponse{
		SessionID: sid,
		Offset:    offset,
	})
}

func (s *Server) handleUploadChunk(w http.ResponseWriter, r *http.Request) {
	sid := r.URL.Query().Get("sessionId")
	stagePath, err := s.uploadStagePath(sid)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	offset, err := strconv.ParseInt(r.Header.Get("X-Sonar-Offset"), 10, 64)
	if err != nil || offset < 0 {
		http.Error(w, "invalid X-Sonar-Offset", http.StatusBadRequest)
		return
	}

	f, err := os.OpenFile(stagePath, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	n, err := io.Copy(f, r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]int64{"offset": offset + n})
}

func (s *Server) handleUploadCommit(w http.ResponseWriter, r *http.Request) {
	var req UploadCommitRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.TargetPath == "" {
		http.Error(w, "targetPath is required", http.StatusBadRequest)
		return
	}
	stagePath, err := s.uploadStagePath(req.SessionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	target := filepath.Clean(req.TargetPath)
	if !req.Overwrite {
		if _, err := os.Lstat(target); err == nil {
			http.Error(w, "target already exists", http.StatusConflict)
			return
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := moveFileCrossFS(stagePath, target); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if req.Mode != 0 {
		_ = os.Chmod(target, os.FileMode(req.Mode&0o777))
	} else {
		_ = os.Chmod(target, 0o644)
	}
	if req.ModTimeNs > 0 {
		mt := time.Unix(0, req.ModTimeNs)
		_ = os.Chtimes(target, mt, mt)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUploadAbort(w http.ResponseWriter, r *http.Request) {
	sid := r.URL.Query().Get("sessionId")
	stagePath, err := s.uploadStagePath(sid)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	_ = os.Remove(stagePath)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleArchivePack(w http.ResponseWriter, r *http.Request) {
	var req ArchivePackRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1024*1024)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.BaseDir == "" || len(req.RelPaths) == 0 || req.ArchivePath == "" {
		http.Error(w, "baseDir, relPaths, and archivePath are required", http.StatusBadRequest)
		return
	}
	absBase, err := filepath.Abs(req.BaseDir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var entries []transfer.PackEntry
	for _, rel := range req.RelPaths {
		target, err := transfer.SafeJoinLocal(absBase, rel)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		err = filepath.WalkDir(target, func(p string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if r.Context().Err() != nil {
				return r.Context().Err()
			}
			info, err := os.Lstat(p)
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return nil
			}
			if transfer.IsJunkName(info.Name()) {
				if info.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			relPath, err := filepath.Rel(absBase, p)
			if err != nil {
				return err
			}
			entries = append(entries, transfer.PackEntry{
				SourcePath: p,
				ArchiveRel: filepath.ToSlash(relPath),
				IsDir:      info.IsDir(),
				Size:       info.Size(),
				Mode:       uint32(info.Mode().Perm()),
				ModTime:    info.ModTime(),
			})
			return nil
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	outPath := filepath.Clean(req.ArchivePath)
	sz, err := transfer.PackTarGz(r.Context(), entries, outPath, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ArchivePackResponse{
		ArchivePath: outPath,
		Size:        sz,
	})
}

func (s *Server) handleArchiveExtract(w http.ResponseWriter, r *http.Request) {
	var req ArchiveExtractRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if req.ArchivePath == "" || req.DestDir == "" {
		http.Error(w, "archivePath and destDir are required", http.StatusBadRequest)
		return
	}
	_, err := transfer.ExtractTarGz(r.Context(), filepath.Clean(req.ArchivePath), filepath.Clean(req.DestDir), transfer.ConflictOverwrite, nil, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleArchiveRemove(w http.ResponseWriter, r *http.Request) {
	var req ArchiveRemoveRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	clean := filepath.Clean(req.ArchivePath)
	if !strings.HasPrefix(filepath.Base(clean), ".sonar-pkg-") {
		http.Error(w, "refusing to remove non-archive path", http.StatusBadRequest)
		return
	}
	_ = os.Remove(clean)
	w.WriteHeader(http.StatusNoContent)
}

func moveFileCrossFS(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// Cross-filesystem fallback: copy to sibling tmp file, then rename atomically.
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + fmt.Sprintf(".sonar-commit-%d", time.Now().UnixNano())
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = in.Close()
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(dst)
		if err2 := os.Rename(tmp, dst); err2 != nil {
			_ = os.Remove(tmp)
			return err
		}
	}
	_ = os.Remove(src)
	return nil
}
