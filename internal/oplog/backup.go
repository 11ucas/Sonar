package oplog

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/trash"
)

func newRandomID(prefix string) string {
	var b [10]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%d-%s", prefix, time.Now().UnixNano(), hex.EncodeToString(b[:]))
}

func (s *Service) backupPath(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" || filepath.Base(id) != id || id == "." || id == ".." {
		return "", fmt.Errorf("%w: invalid backup reference", ErrNoBackup)
	}
	return filepath.Join(s.backupDir, id), nil
}

// createLocalSnapshot copies an existing local file/directory into the
// service backup directory and returns its backup ID.
func (s *Service) createLocalSnapshot(ctx context.Context, src string) (string, error) {
	if err := os.MkdirAll(s.backupDir, 0o700); err != nil {
		return "", err
	}
	id := newRandomID("snap")
	dst, err := s.backupPath(id)
	if err != nil {
		return "", err
	}
	if err := s.local.Copy(ctx, src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return "", fmt.Errorf("oplog: snapshot %s: %w", src, err)
	}
	return id, nil
}

func (s *Service) removeBackup(id string) {
	if s == nil || strings.TrimSpace(id) == "" {
		return
	}
	p, err := s.backupPath(id)
	if err != nil {
		return
	}
	_ = os.RemoveAll(p)
}

// restoreLocalSnapshot replaces or creates dst from a local backup snapshot.
// The restore is staged next to dst so failures do not clobber existing data.
func (s *Service) restoreLocalSnapshot(ctx context.Context, backupID, dst string, replace bool) error {
	bp, err := s.backupPath(backupID)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(bp); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %s", ErrNoBackup, backupID)
		}
		return err
	}
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	if !replace {
		if _, err := os.Lstat(dst); err == nil {
			return fmt.Errorf("oplog: destination already exists: %s", dst)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	staging := filepath.Join(parent, ".sonar-oplog-restore-"+newRandomID("stage"))
	if err := s.local.Copy(ctx, bp, staging); err != nil {
		_ = os.RemoveAll(staging)
		return fmt.Errorf("oplog: stage restore %s: %w", dst, err)
	}
	var oldPath string
	if _, err := os.Lstat(dst); err == nil {
		if !replace {
			_ = os.RemoveAll(staging)
			return fmt.Errorf("oplog: destination already exists: %s", dst)
		}
		oldPath = filepath.Join(parent, ".sonar-oplog-old-"+newRandomID("old"))
		if err := os.Rename(dst, oldPath); err != nil {
			_ = os.RemoveAll(staging)
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		_ = os.RemoveAll(staging)
		return err
	}
	if err := os.Rename(staging, dst); err != nil {
		if oldPath != "" {
			_ = os.Rename(oldPath, dst)
		}
		_ = os.RemoveAll(staging)
		return err
	}
	if oldPath != "" {
		_ = os.RemoveAll(oldPath)
	}
	return nil
}

func (s *Service) deleteTrashRecords(ctx context.Context, paths []string) {
	var clean []string
	for _, p := range paths {
		if strings.TrimSpace(p) != "" {
			clean = append(clean, p)
		}
	}
	if len(clean) == 0 {
		return
	}
	if s.store != nil {
		_ = s.store.DeleteTrashRecords(ctx, clean)
	}
	for _, p := range clean {
		trash.DeleteTrashMetadata(p)
	}
}

func (s *Service) providerFor(hostID string) (provider.FileProvider, error) {
	if s != nil && s.reg != nil {
		if p, ok := s.reg.Get(provider.HostID(hostID)); ok {
			return p, nil
		}
	}
	if hostID == "" || hostID == string(provider.LocalHostID) {
		return s.local, nil
	}
	return nil, fmt.Errorf("oplog: provider unavailable for host %q", hostID)
}

func isNotExist(err error) bool {
	return errors.Is(err, os.ErrNotExist)
}
