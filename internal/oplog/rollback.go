package oplog

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

func (s *Service) execRollback(ctx context.Context, rec store.OperationRecord) ([]RemainingItem, bool, error) {
	meta := parseRecordMeta(rec.MetaJSON)
	switch rec.Action {
	case fileops.OperationActionMove, fileops.OperationActionRename:
		return nil, false, s.rollbackRename(ctx, rec, meta)
	case fileops.OperationActionCopy:
		return nil, false, s.rollbackCopy(ctx, rec, meta)
	case fileops.OperationActionMkdir:
		return nil, false, s.rollbackMkdir(ctx, rec, meta)
	case fileops.OperationActionCreateFile:
		return nil, false, s.rollbackCreateFile(ctx, rec, meta)
	case fileops.OperationActionTrash:
		return nil, false, s.rollbackTrash(ctx, rec, meta)
	case fileops.OperationActionOverwrite:
		return nil, false, s.rollbackOverwrite(ctx, rec, meta)
	case fileops.OperationActionDeletePermanent:
		return nil, false, s.rollbackDeletePermanent(ctx, rec, meta)
	case ActionTransfer:
		return s.execTransferRollback(ctx, rec, meta)
	default:
		return nil, false, fmt.Errorf("oplog: unsupported rollback action %q", rec.Action)
	}
}

func (s *Service) rollbackRename(ctx context.Context, rec store.OperationRecord, meta recordMeta) error {
	p, err := s.providerFor(rec.HostID)
	if err != nil {
		return err
	}
	src := meta.SrcPath
	dst := meta.DstPath
	if dst == "" {
		dst = rec.Path
	}
	if src == "" || dst == "" {
		return errors.New("oplog: rename metadata missing src/dst path")
	}
	if _, err := p.Stat(ctx, dst); err != nil {
		return fmt.Errorf("oplog: moved destination missing %s: %w", dst, err)
	}
	if _, err := p.Stat(ctx, src); err == nil {
		return fmt.Errorf("oplog: original path already exists: %s", src)
	}
	if err := p.Rename(ctx, dst, src); err != nil {
		return fmt.Errorf("oplog: restore rename %s -> %s: %w", dst, src, err)
	}
	s.cleanupCreatedDirs(ctx, p, meta.CreatedDirs)
	return nil
}

func (s *Service) rollbackCopy(ctx context.Context, rec store.OperationRecord, meta recordMeta) error {
	p, err := s.providerFor(rec.HostID)
	if err != nil {
		return err
	}
	dst := meta.DstPath
	if dst == "" {
		dst = rec.Path
	}
	if dst == "" {
		return errors.New("oplog: copy metadata missing destination path")
	}
	ent, err := p.Stat(ctx, dst)
	if err != nil {
		return fmt.Errorf("oplog: copied destination missing %s: %w", dst, err)
	}
	if ent.IsDir {
		if err := p.DeletePermanent(ctx, dst); err != nil {
			return fmt.Errorf("oplog: remove copied directory %s: %w", dst, err)
		}
		return nil
	}
	if err := removeFilePath(ctx, p, dst); err != nil {
		return fmt.Errorf("oplog: remove copied file %s: %w", dst, err)
	}
	return nil
}

func (s *Service) rollbackMkdir(ctx context.Context, rec store.OperationRecord, meta recordMeta) error {
	p, err := s.providerFor(rec.HostID)
	if err != nil {
		return err
	}
	dir := meta.DstPath
	if dir == "" {
		dir = rec.Path
	}
	if dir == "" {
		return errors.New("oplog: mkdir metadata missing directory path")
	}
	ent, err := p.Stat(ctx, dir)
	if err != nil {
		return fmt.Errorf("oplog: created directory missing %s: %w", dir, err)
	}
	if !ent.IsDir {
		return fmt.Errorf("oplog: %s is no longer a directory", dir)
	}
	if err := removeEmptyDir(ctx, p, dir); err != nil {
		return fmt.Errorf("oplog: remove created directory %s: %w", dir, err)
	}
	return nil
}

func (s *Service) rollbackCreateFile(ctx context.Context, rec store.OperationRecord, meta recordMeta) error {
	p, err := s.providerFor(rec.HostID)
	if err != nil {
		return err
	}
	path := meta.DstPath
	if path == "" {
		path = rec.Path
	}
	if path == "" {
		return errors.New("oplog: create_file metadata missing path")
	}
	ent, err := p.Stat(ctx, path)
	if err != nil {
		return fmt.Errorf("oplog: created file missing %s: %w", path, err)
	}
	if ent.IsDir {
		return fmt.Errorf("oplog: %s is now a directory", path)
	}
	if err := removeFilePath(ctx, p, path); err != nil {
		return fmt.Errorf("oplog: remove created file %s: %w", path, err)
	}
	return nil
}

func (s *Service) rollbackTrash(ctx context.Context, rec store.OperationRecord, meta recordMeta) error {
	p, err := s.providerFor(rec.HostID)
	if err != nil {
		return err
	}
	original := meta.SrcPath
	if original == "" {
		original = rec.Path
	}
	trashed := meta.TrashedPath
	if trashed == "" {
		return fmt.Errorf("%w: trashed location missing from metadata", ErrNoBackup)
	}
	if original == "" {
		return errors.New("oplog: trash metadata missing original path")
	}
	if _, err := p.Stat(ctx, original); err == nil {
		return fmt.Errorf("oplog: original path already exists: %s", original)
	}
	if _, err := p.Stat(ctx, trashed); err != nil {
		return fmt.Errorf("%w: trashed item %s unavailable: %v", ErrNoBackup, trashed, err)
	}
	if err := p.Rename(ctx, trashed, original); err != nil {
		return fmt.Errorf("oplog: restore from trash %s -> %s: %w", trashed, original, err)
	}
	s.deleteTrashRecords(ctx, []string{trashed})
	return nil
}

func (s *Service) rollbackDeletePermanent(ctx context.Context, rec store.OperationRecord, meta recordMeta) error {
	path := meta.SrcPath
	if path == "" {
		path = rec.Path
	}
	if path == "" {
		return errors.New("oplog: delete_permanent metadata missing path")
	}
	if meta.BackupPath == "" {
		return fmt.Errorf("%w: no snapshot for permanently deleted path %s", ErrNoBackup, path)
	}
	if rec.HostID != "" && rec.HostID != string(provider.LocalHostID) {
		return fmt.Errorf("oplog: snapshot restore is only supported for local host (got %q)", rec.HostID)
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("oplog: path already exists: %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := s.restoreLocalSnapshot(ctx, meta.BackupPath, path, false); err != nil {
		return fmt.Errorf("oplog: restore permanently deleted path %s: %w", path, err)
	}
	return nil
}

func (s *Service) rollbackOverwrite(ctx context.Context, rec store.OperationRecord, meta recordMeta) error {
	p, err := s.providerFor(rec.HostID)
	if err != nil {
		return err
	}
	dst := meta.DstPath
	if dst == "" {
		dst = rec.Path
	}
	src := meta.SrcPath
	if dst == "" {
		return errors.New("oplog: overwrite metadata missing destination path")
	}
	backupReady := false
	if meta.BackupPath != "" {
		if bp, berr := s.backupPath(meta.BackupPath); berr == nil {
			if _, statErr := os.Lstat(bp); statErr == nil {
				backupReady = true
			}
		}
	}
	trashReady := false
	if meta.TrashedPath != "" {
		if _, statErr := p.Stat(ctx, meta.TrashedPath); statErr == nil {
			trashReady = true
		}
	}
	if !backupReady && !trashReady {
		return fmt.Errorf("%w: no recoverable backup or trash copy for %s", ErrNoBackup, dst)
	}
	mode := meta.OverwriteOp
	if mode == "" {
		return errors.New("oplog: overwrite metadata missing overwrite_op")
	}
	switch mode {
	case "move":
		if src == "" {
			return errors.New("oplog: overwrite move metadata missing source path")
		}
		if _, err := p.Stat(ctx, src); err == nil {
			return fmt.Errorf("oplog: original source path already exists: %s", src)
		}
		if _, err := p.Stat(ctx, dst); err != nil {
			return fmt.Errorf("oplog: moved destination missing %s: %w", dst, err)
		}
		if err := p.Rename(ctx, dst, src); err != nil {
			return fmt.Errorf("oplog: restore moved source %s -> %s: %w", dst, src, err)
		}
		if err := s.restoreOverwriteTarget(ctx, p, rec.HostID, meta, dst, false); err != nil {
			if revertErr := p.Rename(ctx, src, dst); revertErr != nil {
				return fmt.Errorf("oplog: restore overwritten target %s failed: %v (revert move failed: %v)", dst, err, revertErr)
			}
			return fmt.Errorf("oplog: restore overwritten target %s: %w", dst, err)
		}
	case "copy", "write":
		if err := s.restoreOverwriteTarget(ctx, p, rec.HostID, meta, dst, true); err != nil {
			return fmt.Errorf("oplog: restore overwritten target %s: %w", dst, err)
		}
	default:
		return fmt.Errorf("oplog: unsupported overwrite mode %q", mode)
	}
	if meta.TrashedPath != "" {
		if _, err := p.Stat(ctx, meta.TrashedPath); err == nil {
			_ = p.DeletePermanent(ctx, meta.TrashedPath)
		}
		s.deleteTrashRecords(ctx, []string{meta.TrashedPath})
	}
	return nil
}

func (s *Service) restoreOverwriteTarget(ctx context.Context, p provider.FileProvider, hostID string, meta recordMeta, dst string, replace bool) error {
	if meta.BackupPath != "" {
		bp, err := s.backupPath(meta.BackupPath)
		if err == nil {
			if _, statErr := os.Lstat(bp); statErr == nil {
				if hostID != "" && hostID != string(provider.LocalHostID) {
					return fmt.Errorf("oplog: snapshot restore is only supported for local host (got %q)", hostID)
				}
				return s.restoreLocalSnapshot(ctx, meta.BackupPath, dst, replace)
			}
		}
	}
	trashed := meta.TrashedPath
	if trashed == "" {
		return fmt.Errorf("%w: snapshot/trash source unavailable for %s", ErrNoBackup, dst)
	}
	if _, err := p.Stat(ctx, trashed); err != nil {
		return fmt.Errorf("%w: trashed path %s unavailable: %v", ErrNoBackup, trashed, err)
	}
	if replace {
		if err := replacePathWithTrash(ctx, p, trashed, dst); err != nil {
			return err
		}
	} else {
		if _, err := p.Stat(ctx, dst); err == nil {
			return fmt.Errorf("oplog: destination already exists: %s", dst)
		}
		if err := p.Rename(ctx, trashed, dst); err != nil {
			return err
		}
	}
	s.deleteTrashRecords(ctx, []string{trashed})
	return nil
}

func replacePathWithTrash(ctx context.Context, p provider.FileProvider, trashed, dst string) error {
	oldPath := ""
	if _, err := p.Stat(ctx, dst); err == nil {
		oldPath = dst + ".sonar-oplog-old-" + newRandomID("tmp")
		if err := p.Rename(ctx, dst, oldPath); err != nil {
			return fmt.Errorf("move existing target aside: %w", err)
		}
	}
	if err := p.Rename(ctx, trashed, dst); err != nil {
		if oldPath != "" {
			_ = p.Rename(ctx, oldPath, dst)
		}
		return fmt.Errorf("restore trashed target: %w", err)
	}
	if oldPath != "" {
		_ = p.DeletePermanent(ctx, oldPath)
	}
	return nil
}

func (s *Service) cleanupCreatedDirs(ctx context.Context, p provider.FileProvider, dirs []string) {
	for i := len(dirs) - 1; i >= 0; i-- {
		dir := dirs[i]
		if dir == "" {
			continue
		}
		if entries, err := p.ListDir(ctx, dir); err == nil && len(entries) == 0 {
			_ = removeEmptyDir(ctx, p, dir)
		}
	}
}

func removeEmptyDir(ctx context.Context, p provider.FileProvider, dir string) error {
	entries, err := p.ListDir(ctx, dir)
	if err != nil {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("directory not empty: %s (%d entries)", dir, len(entries))
	}
	return removeSingle(ctx, p, dir)
}

func removeFilePath(ctx context.Context, p provider.FileProvider, path string) error {
	return removeSingle(ctx, p, path)
}

func removeSingle(ctx context.Context, p provider.FileProvider, path string) error {
	if safe, ok := p.(provider.SafeFileProvider); ok && p.Capabilities().SafeMutations {
		err := safe.RemoveSingle(ctx, path)
		if err == nil || !errors.Is(err, provider.ErrUnsupported) {
			return err
		}
	}
	return p.DeletePermanent(ctx, path)
}
