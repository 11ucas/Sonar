package transfer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

var errChecksumMismatch = errors.New("checksum mismatch")

func (m *Manager) shouldVerifyChecksum(mt *managedTask) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mt != nil && mt.cp.VerifyChecksum != nil {
		return *mt.cp.VerifyChecksum
	}
	return m.verifyChecksum
}

func (m *Manager) verifyChecksumEnabledLocked(mt *managedTask) bool {
	if mt != nil && mt.cp.VerifyChecksum != nil {
		return *mt.cp.VerifyChecksum
	}
	return m.verifyChecksum
}

func (m *Manager) hashProviderPath(ctx context.Context, p provider.FileProvider, rawPath string) (string, error) {
	var (
		rc  io.ReadCloser
		err error
	)
	if p.HostID() == provider.LocalHostID {
		rc, err = os.Open(rawPath)
	} else {
		rc, _, err = p.OpenRead(ctx, rawPath, provider.ReadRange{})
	}
	if err != nil {
		return "", err
	}
	defer rc.Close()

	h := sha256.New()
	buf := make([]byte, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, rerr := rc.Read(buf)
		if n > 0 {
			_, _ = h.Write(buf[:n])
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return "", rerr
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// verifyItemChecksum compares SHA-256 digests of the source and destination.
func (m *Manager) verifyItemChecksum(ctx context.Context, sp, dp provider.FileProvider, it store.TransferItemRecord) error {
	if it.IsDir || it.Status == string(ItemSkipped) {
		return nil
	}
	srcHash, err := m.hashProviderPath(ctx, sp, it.SourcePath)
	if err != nil {
		return fmt.Errorf("verify checksum source %q: %w", it.RelPath, err)
	}
	dstHash, err := m.hashProviderPath(ctx, dp, it.DestPath)
	if err != nil {
		return fmt.Errorf("verify checksum destination %q: %w", it.RelPath, err)
	}
	if srcHash != dstHash {
		return fmt.Errorf("%w for %q: source sha256 %s, destination sha256 %s",
			errChecksumMismatch, it.RelPath, shortHash(srcHash), shortHash(dstHash))
	}
	return nil
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

func (m *Manager) verifyAllTaskItems(ctx context.Context, mt *managedTask, sp, dp provider.FileProvider) error {
	m.mu.Lock()
	items := append([]store.TransferItemRecord(nil), mt.items...)
	m.mu.Unlock()
	for _, it := range items {
		if it.IsDir || it.Status == string(ItemSkipped) {
			continue
		}
		if err := m.verifyItemChecksum(ctx, sp, dp, it); err != nil {
			return err
		}
	}
	return nil
}
