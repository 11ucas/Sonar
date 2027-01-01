package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

func (m *Manager) runTask(ctx context.Context, mt *managedTask) {
	var runErr error
	defer func() {
		m.finishTask(mt, runErr)
	}()

	sp, ok := m.reg.Get(provider.HostID(mt.rec.SourceHostID))
	if !ok {
		runErr = fmt.Errorf("source host not found: %s", mt.rec.SourceHostID)
		return
	}
	dp, ok := m.reg.Get(provider.HostID(mt.rec.DestHostID))
	if !ok {
		runErr = fmt.Errorf("destination host not found: %s", mt.rec.DestHostID)
		return
	}

	// Step 1: Scan source tree if not already scanned & persisted.
	m.mu.Lock()
	needsScan := len(mt.items) == 0 && !mt.cp.ArchivePacked
	m.mu.Unlock()

	if needsScan {
		if err := m.scanTaskSources(ctx, mt, sp, dp); err != nil {
			runErr = err
			return
		}
	}

	// Check if empty (e.g., all skipped by conflict policy or only symlinks).
	m.mu.Lock()
	totalItems := len(mt.items)
	useArchive := mt.rec.ArchiveMode
	dir := Direction(mt.rec.Direction)
	m.mu.Unlock()

	if totalItems == 0 {
		return
	}

	// Step 2: Execute either Archive Mode (>50 files, Local <-> Archive-capable Remote) or Per-File Mode.
	if useArchive && dir == DirectionUpload {
		if ap, ok := dp.(provider.ArchiveTransferProvider); ok {
			if err := m.runArchiveUpload(ctx, mt, dp, ap); err == nil {
				return
			} else if ctx.Err() != nil {
				runErr = ctx.Err()
				return
			} else if isArchiveFallbackError(err) {
				// Graceful fallback to concurrent per-file upload.
				m.disableArchiveMode(mt)
			} else {
				runErr = err
				return
			}
		} else {
			m.disableArchiveMode(mt)
		}
	} else if useArchive && dir == DirectionDownload {
		if ap, ok := sp.(provider.ArchiveTransferProvider); ok {
			if err := m.runArchiveDownload(ctx, mt, sp, ap); err == nil {
				return
			} else if ctx.Err() != nil {
				runErr = ctx.Err()
				return
			} else if isArchiveFallbackError(err) {
				// Graceful fallback to concurrent per-file download.
				m.disableArchiveMode(mt)
			} else {
				runErr = err
				return
			}
		} else {
			m.disableArchiveMode(mt)
		}
	}

	runErr = m.runPerFileTransfer(ctx, mt, sp, dp)
}

func (m *Manager) finishTask(mt *managedTask, runErr error) {
	m.mu.Lock()
	mt.runCancel = nil
	if m.activeCount > 0 {
		m.activeCount--
	}
	mt.speedBytesPerSec = 0
	action := mt.action
	mt.action = actionNone

	// Task may already have been deleted by DeleteRecord.
	_, stillExists := m.tasks[mt.rec.ID]
	now := time.Now().UnixMilli()
	mt.rec.UpdatedAt = now

	var cleanupNeeded bool
	var onDone []func(TaskView)

	if !stillExists {
		m.mu.Unlock()
		m.wakeScheduler()
		return
	}

	switch {
	case action == actionCancel:
		mt.rec.Status = string(StatusCanceled)
		mt.rec.ErrorMsg = ""
		mt.rec.CompletedAt = now
		mt.cp.ChecksumVerified = false
		cleanupNeeded = true
		onDone = mt.onDone
		mt.onDone = nil
	case action == actionPause || errors.Is(runErr, context.Canceled):
		mt.rec.Status = string(StatusPaused)
		mt.rec.ErrorMsg = ""
		mt.cp.ChecksumVerified = false
	case runErr != nil:
		mt.rec.Status = string(StatusFailed)
		mt.rec.ErrorMsg = runErr.Error()
		mt.rec.CompletedAt = now
		mt.cp.ChecksumVerified = false
		onDone = mt.onDone
		mt.onDone = nil
	default:
		mt.rec.Status = string(StatusCompleted)
		mt.rec.Phase = ""
		mt.rec.ErrorMsg = ""
		mt.rec.CompletedAt = now
		if mt.rec.TotalBytes > 0 && mt.rec.TransferredBytes < mt.rec.TotalBytes {
			mt.rec.TransferredBytes = mt.rec.TotalBytes
		}
		if mt.rec.TotalFiles > 0 {
			mt.rec.CompletedFiles = mt.rec.TotalFiles
		}
		mt.cp.ChecksumVerified = m.verifyChecksumEnabledLocked(mt)
		onDone = mt.onDone
		mt.onDone = nil
	}

	cpBytes, _ := json.Marshal(mt.cp)
	mt.rec.CheckpointJSON = string(cpBytes)
	recCopy := mt.rec
	cpCopy := mt.cp
	itemsCopy := append([]store.TransferItemRecord(nil), mt.items...)
	view := m.taskViewLocked(mt)
	m.mu.Unlock()

	if cleanupNeeded {
		m.cleanupTaskArtifacts(recCopy, cpCopy, itemsCopy)
	}
	m.persistTask(recCopy)
	if Status(recCopy.Status).IsTerminal() {
		m.recordTransferOperation(recCopy, itemsCopy)
		m.pruneHistory()
	}
	m.wakeScheduler()
	m.notify(true)
	for _, fn := range onDone {
		fn(view)
	}
}

func (m *Manager) disableArchiveMode(mt *managedTask) {
	m.mu.Lock()
	mt.rec.ArchiveMode = false
	mt.cp.ArchiveLocalPath = ""
	mt.cp.ArchiveRemotePath = ""
	mt.cp.ArchivePacked = false
	mt.cp.ArchiveUploaded = false
	mt.cp.ArchiveDownloaded = false
	cpBytes, _ := json.Marshal(mt.cp)
	mt.rec.CheckpointJSON = string(cpBytes)
	recCopy := mt.rec
	m.mu.Unlock()
	m.persistTask(recCopy)
}

func (m *Manager) scanTaskSources(ctx context.Context, mt *managedTask, sp, dp provider.FileProvider) error {
	var (
		items           []store.TransferItemRecord
		totalFiles      int
		totalBytes      int64
		skippedSymlinks int
	)

	m.mu.Lock()
	srcPaths := append([]string(nil), mt.srcPaths...)
	destDir := mt.rec.DestDir
	defaultPolicy := ConflictPolicy(mt.rec.ConflictPolicy)
	perSource := mt.cp.PerSourcePolicy
	rootNames := mt.cp.RootNameOverrides
	m.mu.Unlock()

	if perSource == nil {
		perSource = map[string]ConflictPolicy{}
	}

	resolvedRenames := make(map[string]string)

	var walk func(srcPath, relBase string, topPolicy ConflictPolicy) error
	walk = func(srcPath, relBase string, topPolicy ConflictPolicy) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var (
			ent provider.Entry
			err error
		)
		if sp.HostID() == provider.LocalHostID {
			info, lerr := os.Lstat(srcPath)
			if lerr != nil {
				return lerr
			}
			if info.Mode()&os.ModeSymlink != 0 {
				skippedSymlinks++
				return nil
			}
			ent = provider.Entry{
				HostID:  provider.LocalHostID,
				Path:    srcPath,
				Name:    info.Name(),
				IsDir:   info.IsDir(),
				Size:    info.Size(),
				Mode:    uint32(info.Mode().Perm()),
				ModTime: info.ModTime(),
			}
		} else {
			ent, err = sp.Stat(ctx, srcPath)
			if err != nil {
				return err
			}
			if ent.Symlink != "" {
				skippedSymlinks++
				return nil
			}
		}

		name := ent.Name
		if name == "" {
			name = baseNameForProvider(sp, srcPath)
		}
		if relBase == "" {
			if override := strings.TrimSpace(rootNames[srcPath]); override != "" {
				name = override
			}
		}
		if IsJunkName(name) {
			return nil
		}

		rel := relBase
		if rel == "" {
			rel = name
		}

		dstPath, err := joinRelForProvider(dp, destDir, rel, ent.IsDir)
		if err != nil {
			return err
		}

		if ent.IsDir {
			items = append(items, store.TransferItemRecord{
				TaskID:     mt.rec.ID,
				RelPath:    rel,
				SourcePath: srcPath,
				DestPath:   dstPath,
				IsDir:      true,
				Mode:       ent.Mode,
				ModTimeNs:  ent.ModTime.UnixNano(),
				Status:     string(ItemPending),
			})
			children, err := sp.ListDir(ctx, srcPath)
			if err != nil {
				return err
			}
			for _, child := range children {
				if err := ctx.Err(); err != nil {
					return err
				}
				if child.Symlink != "" {
					skippedSymlinks++
					continue
				}
				if IsJunkName(child.Name) {
					continue
				}
				childRel := rel + "/" + child.Name
				if err := walk(child.Path, childRel, topPolicy); err != nil {
					return err
				}
			}
			return nil
		}

		// Regular file.
		etag := ""
		if mp, ok := sp.(provider.MultipartUploadProvider); ok {
			etag, _ = mp.ObjectETag(ctx, srcPath)
		}
		items = append(items, store.TransferItemRecord{
			TaskID:     mt.rec.ID,
			RelPath:    rel,
			SourcePath: srcPath,
			DestPath:   dstPath,
			IsDir:      false,
			Size:       ent.Size,
			Mode:       ent.Mode,
			ModTimeNs:  ent.ModTime.UnixNano(),
			SourceETag: etag,
			Status:     string(ItemPending),
		})
		totalFiles++
		totalBytes += ent.Size
		return nil
	}

	for _, rawSrc := range srcPaths {
		policy := defaultPolicy
		if p, ok := perSource[rawSrc]; ok && p != "" {
			policy = p
		}
		if policy == ConflictSkip {
			// Check if top-level already exists before skipping.
			ent, err := sp.Stat(ctx, rawSrc)
			if err == nil {
				name := ent.Name
				if name == "" {
					name = baseNameForProvider(sp, rawSrc)
				}
				if dstPath, err := joinChildForProvider(dp, destDir, name, ent.IsDir); err == nil {
					if _, err := dp.Stat(ctx, dstPath); err == nil {
						continue
					}
				}
			}
		}

		topName := baseNameForProvider(sp, rawSrc)
		if override := strings.TrimSpace(rootNames[rawSrc]); override != "" {
			topName = override
		}
		relRoot := topName
		if policy == ConflictRename {
			ent, err := sp.Stat(ctx, rawSrc)
			if err == nil && !ent.IsDir {
				if dstPath, err := joinChildForProvider(dp, destDir, topName, false); err == nil {
					if _, err := dp.Stat(ctx, dstPath); err == nil {
						if _, renamed, err := uniqueRemotePath(ctx, dp, destDir, topName, false); err == nil {
							relRoot = renamed
							resolvedRenames[topName] = renamed
						}
					}
				}
			}
		}

		if err := walk(rawSrc, relRoot, policy); err != nil {
			return err
		}
	}

	sortItemsForCreation(items)

	// Decide whether to activate >50 files archive optimization.
	archiveMode := false
	dir := Direction(mt.rec.Direction)
	if totalFiles > m.opts.ArchiveThreshold && (dir == DirectionUpload || dir == DirectionDownload) {
		var remoteProv provider.FileProvider
		if dir == DirectionUpload {
			remoteProv = dp
		} else {
			remoteProv = sp
		}
		if ap, ok := remoteProv.(provider.ArchiveTransferProvider); ok && ap.SupportsArchiveTransfer(ctx) {
			if dir == DirectionUpload {
				archiveMode = true
			} else if _, _, ok := commonRemoteParent(sp, srcPaths); ok {
				archiveMode = true
			}
		}
	}

	// Update display name with total file count for folders / batches.
	m.mu.Lock()
	mt.items = items
	mt.rec.TotalFiles = totalFiles
	mt.rec.TotalBytes = totalBytes
	mt.rec.SkippedSymlinks = skippedSymlinks
	mt.rec.ArchiveMode = archiveMode
	mt.cp.ResolvedRenames = resolvedRenames
	if totalFiles > 1 && !strings.Contains(mt.rec.DisplayName, "(") {
		base := baseNameForProvider(sp, srcPaths[0])
		if len(srcPaths) == 1 {
			mt.rec.DisplayName = fmt.Sprintf("%s (%d)", base, totalFiles)
		} else {
			mt.rec.DisplayName = fmt.Sprintf("%s (+%d, %d files)", base, len(srcPaths)-1, totalFiles)
		}
	}
	cpBytes, _ := json.Marshal(mt.cp)
	mt.rec.CheckpointJSON = string(cpBytes)
	mt.rec.UpdatedAt = time.Now().UnixMilli()
	recCopy := mt.rec
	m.mu.Unlock()

	if m.store != nil {
		if err := m.store.ReplaceTransferItems(ctx, mt.rec.ID, items); err != nil {
			return err
		}
		_ = m.store.UpsertTransfer(ctx, recCopy)
	}
	m.notify(true)
	return nil
}

// runArchiveUpload handles >50 file Local -> Remote transfers via .tar.gz + resumable upload + remote extract.
func (m *Manager) runArchiveUpload(ctx context.Context, mt *managedTask, dp provider.FileProvider, ap provider.ArchiveTransferProvider) error {
	m.setTaskPhase(mt, StatusPacking, PhasePacking)

	m.mu.Lock()
	localArchive := mt.cp.ArchiveLocalPath
	if localArchive == "" {
		localArchive = filepath.Join(m.opts.CacheDir, fmt.Sprintf(".sonar-pkg-%s.tar.gz", mt.rec.ID))
		mt.cp.ArchiveLocalPath = localArchive
	}
	remoteArchive := mt.cp.ArchiveRemotePath
	if remoteArchive == "" {
		remoteArchive = ap.ArchiveTempPath(mt.rec.DestDir, mt.rec.ID)
		mt.cp.ArchiveRemotePath = remoteArchive
	}
	alreadyPacked := mt.cp.ArchivePacked
	alreadyUploaded := mt.cp.ArchiveUploaded
	archiveSize := mt.cp.ArchiveSize
	destDir := mt.rec.DestDir
	items := append([]store.TransferItemRecord(nil), mt.items...)
	defaultPolicy := ConflictPolicy(mt.rec.ConflictPolicy)
	m.mu.Unlock()

	// Phase 1: Pack local files into .tar.gz (skipping or renaming existing remote collisions up front).
	if !alreadyPacked || !fileExists(localArchive) {
		var packEntries []PackEntry
		for _, it := range items {
			rel := it.RelPath
			if !it.IsDir && (defaultPolicy == ConflictSkip || defaultPolicy == ConflictRename) {
				if _, err := dp.Stat(ctx, it.DestPath); err == nil {
					if defaultPolicy == ConflictSkip {
						continue
					}
					if defaultPolicy == ConflictRename {
						parentDir := parentDirForProvider(dp, it.DestPath)
						base := baseNameForProvider(dp, it.DestPath)
						if _, renamed, err := uniqueRemotePath(ctx, dp, parentDir, base, false); err == nil {
							if idx := strings.LastIndexByte(rel, '/'); idx >= 0 {
								rel = rel[:idx+1] + renamed
							} else {
								rel = renamed
							}
						}
					}
				}
			}
			packEntries = append(packEntries, PackEntry{
				SourcePath: it.SourcePath,
				ArchiveRel: rel,
				IsDir:      it.IsDir,
				Size:       it.Size,
				Mode:       it.Mode,
				ModTime:    time.Unix(0, it.ModTimeNs),
			})
		}

		sz, err := PackTarGz(ctx, packEntries, localArchive, func(packed int) {
			m.mu.Lock()
			mt.rec.CompletedFiles = packed
			m.mu.Unlock()
			m.notify(false)
		})
		if err != nil {
			return err
		}
		archiveSize = sz
		m.mu.Lock()
		mt.cp.ArchiveSize = sz
		mt.cp.ArchivePacked = true
		mt.rec.TotalBytes = sz
		mt.rec.TransferredBytes = 0
		mt.rec.CompletedFiles = 0
		cpBytes, _ := json.Marshal(mt.cp)
		mt.rec.CheckpointJSON = string(cpBytes)
		recCopy := mt.rec
		m.mu.Unlock()
		m.persistTask(recCopy)
	}

	// Phase 2: Resumable upload of the .tar.gz archive to remote temp path.
	if !alreadyUploaded {
		m.setTaskPhase(mt, StatusRunning, PhaseTransferring)
		err := m.withRetry(ctx, func() error {
			return m.uploadLocalFileResumable(ctx, mt, dp, localArchive, remoteArchive, archiveSize, 0o600, time.Now(), true)
		})
		if err != nil {
			return err
		}
		m.mu.Lock()
		mt.cp.ArchiveUploaded = true
		cpBytes, _ := json.Marshal(mt.cp)
		mt.rec.CheckpointJSON = string(cpBytes)
		recCopy := mt.rec
		m.mu.Unlock()
		m.persistTask(recCopy)
	}

	// Phase 3: Extract on remote host.
	m.setTaskPhase(mt, StatusExtracting, PhaseExtracting)
	if err := dp.Mkdir(ctx, destDir); err != nil && !errors.Is(err, provider.ErrConflict) {
		// Mkdir may already exist; ignore non-fatal already-exists errors.
	}
	extractErr := ap.ExtractArchive(ctx, remoteArchive, destDir)

	// Phase 4: Always clean up both remote & local temporary archive files.
	m.setTaskPhase(mt, StatusExtracting, PhaseCleaning)
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	_ = ap.RemoveArchive(cleanupCtx, remoteArchive)
	cancel()
	_ = os.Remove(localArchive)

	if extractErr != nil {
		return fmt.Errorf("remote extract archive: %w", extractErr)
	}
	if m.shouldVerifyChecksum(mt) {
		srcProv, ok := m.reg.Get(provider.HostID(mt.rec.SourceHostID))
		if !ok {
			return fmt.Errorf("source host not found: %s", mt.rec.SourceHostID)
		}
		if err := m.verifyAllTaskItems(ctx, mt, srcProv, dp); err != nil {
			return err
		}
	}

	// Mark all items completed.
	m.mu.Lock()
	for i := range mt.items {
		mt.items[i].Status = string(ItemCompleted)
		mt.items[i].TransferredBytes = mt.items[i].Size
	}
	mt.rec.CompletedFiles = mt.rec.TotalFiles
	mt.rec.TransferredBytes = mt.rec.TotalBytes
	m.mu.Unlock()
	if m.store != nil {
		_ = m.store.ReplaceTransferItems(ctx, mt.rec.ID, mt.items)
	}
	return nil
}

// runArchiveDownload handles >50 file Remote -> Local transfers via remote pack + resumable download + local safe extract.
func (m *Manager) runArchiveDownload(ctx context.Context, mt *managedTask, sp provider.FileProvider, ap provider.ArchiveTransferProvider) error {
	baseDir, relPaths, ok := commonRemoteParent(sp, mt.srcPaths)
	if !ok {
		return errArchiveFallback
	}

	m.setTaskPhase(mt, StatusPacking, PhasePacking)

	m.mu.Lock()
	localArchive := mt.cp.ArchiveLocalPath
	if localArchive == "" {
		localArchive = filepath.Join(m.opts.CacheDir, fmt.Sprintf(".sonar-pkg-%s.tar.gz", mt.rec.ID))
		mt.cp.ArchiveLocalPath = localArchive
	}
	remoteArchive := mt.cp.ArchiveRemotePath
	if remoteArchive == "" {
		remoteArchive = ap.ArchiveTempPath(baseDir, mt.rec.ID)
		mt.cp.ArchiveRemotePath = remoteArchive
	}
	alreadyPacked := mt.cp.ArchivePacked
	alreadyDownloaded := mt.cp.ArchiveDownloaded
	archiveSize := mt.cp.ArchiveSize
	destDir := mt.rec.DestDir
	defaultPolicy := ConflictPolicy(mt.rec.ConflictPolicy)
	perSource := mt.cp.PerSourcePolicy
	m.mu.Unlock()

	// Phase 1: Pack on remote host.
	if !alreadyPacked {
		sz, err := ap.PackArchive(ctx, baseDir, relPaths, remoteArchive)
		if err != nil {
			return fmt.Errorf("%w: %v", errArchiveFallback, err)
		}
		archiveSize = sz
		m.mu.Lock()
		mt.cp.ArchiveSize = sz
		mt.cp.ArchivePacked = true
		mt.rec.TotalBytes = sz
		mt.rec.TransferredBytes = 0
		cpBytes, _ := json.Marshal(mt.cp)
		mt.rec.CheckpointJSON = string(cpBytes)
		recCopy := mt.rec
		m.mu.Unlock()
		m.persistTask(recCopy)
	}

	// Phase 2: Resumable download of remote archive to local temp path.
	if !alreadyDownloaded || !fileExists(localArchive) {
		m.setTaskPhase(mt, StatusRunning, PhaseTransferring)
		err := m.withRetry(ctx, func() error {
			return m.downloadRemoteFileToLocal(ctx, mt, sp, remoteArchive, localArchive, archiveSize, "", 0, 0o600, time.Time{}, true)
		})
		if err != nil {
			return err
		}
		m.mu.Lock()
		mt.cp.ArchiveDownloaded = true
		cpBytes, _ := json.Marshal(mt.cp)
		mt.rec.CheckpointJSON = string(cpBytes)
		recCopy := mt.rec
		m.mu.Unlock()
		m.persistTask(recCopy)
	}

	// Phase 3: Safely extract locally with conflict handling.
	m.setTaskPhase(mt, StatusExtracting, PhaseExtracting)
	topPolicyByName := make(map[string]ConflictPolicy)
	for rawSrc, pol := range perSource {
		topPolicyByName[baseNameForProvider(sp, rawSrc)] = pol
	}
	res, extractErr := ExtractTarGz(ctx, localArchive, destDir, defaultPolicy, func(topName string) ConflictPolicy {
		return topPolicyByName[topName]
	}, func(extracted int) {
		m.mu.Lock()
		mt.rec.CompletedFiles = extracted
		m.mu.Unlock()
		m.notify(false)
	})

	// Phase 4: Always delete remote & local temporary archive files.
	m.setTaskPhase(mt, StatusExtracting, PhaseCleaning)
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	_ = ap.RemoveArchive(cleanupCtx, remoteArchive)
	cancel()
	_ = os.Remove(localArchive)
	_ = os.Remove(localArchive + ".sonar.part")

	if extractErr != nil {
		return fmt.Errorf("local extract archive: %w", extractErr)
	}
	if m.shouldVerifyChecksum(mt) {
		dstProv, ok := m.reg.Get(provider.HostID(mt.rec.DestHostID))
		if !ok {
			return fmt.Errorf("destination host not found: %s", mt.rec.DestHostID)
		}
		if err := m.verifyAllTaskItems(ctx, mt, sp, dstProv); err != nil {
			return err
		}
	}

	m.mu.Lock()
	mt.rec.SkippedSymlinks += res.SkippedSymlinks
	for i := range mt.items {
		mt.items[i].Status = string(ItemCompleted)
		mt.items[i].TransferredBytes = mt.items[i].Size
	}
	mt.rec.CompletedFiles = mt.rec.TotalFiles
	mt.rec.TransferredBytes = mt.rec.TotalBytes
	m.mu.Unlock()
	if m.store != nil {
		_ = m.store.ReplaceTransferItems(ctx, mt.rec.ID, mt.items)
	}
	return nil
}

// runPerFileTransfer executes directory creation + concurrent resumable file transfers.
func (m *Manager) runPerFileTransfer(ctx context.Context, mt *managedTask, sp, dp provider.FileProvider) error {
	m.setTaskPhase(mt, StatusRunning, PhaseTransferring)

	m.mu.Lock()
	items := append([]store.TransferItemRecord(nil), mt.items...)
	defaultPolicy := ConflictPolicy(mt.rec.ConflictPolicy)
	m.mu.Unlock()

	// 1. Ensure destination root and all directories exist first.
	if dp.HostID() == provider.LocalHostID {
		if err := os.MkdirAll(mt.rec.DestDir, 0o755); err != nil {
			return err
		}
	} else {
		_ = dp.Mkdir(ctx, mt.rec.DestDir)
	}

	var fileIndices []int
	for i, it := range items {
		if it.Status == string(ItemCompleted) || it.Status == string(ItemSkipped) {
			continue
		}
		if it.IsDir {
			if err := ctx.Err(); err != nil {
				return err
			}
			createdDir := false
			if dp.HostID() == provider.LocalHostID {
				if _, statErr := os.Stat(it.DestPath); statErr != nil {
					createdDir = true
				}
				if err := os.MkdirAll(it.DestPath, 0o755); err != nil {
					return err
				}
			} else {
				if _, statErr := dp.Stat(ctx, it.DestPath); statErr != nil {
					createdDir = true
				}
				if safeProv, ok := dp.(provider.SafeFileProvider); ok && dp.Capabilities().SafeMutations {
					_ = safeProv.MkdirSingle(ctx, it.DestPath)
				} else {
					err := dp.Mkdir(ctx, it.DestPath)
					if err != nil && !errors.Is(err, provider.ErrConflict) && !errors.Is(err, provider.ErrUnsupported) {
						// If directory already exists on remote, ignore.
						if _, statErr := dp.Stat(ctx, it.DestPath); statErr != nil {
							return err
						}
					}
				}
			}
			if createdDir {
				cpBytes, _ := json.Marshal(ItemCheckpoint{CreatedDir: true})
				m.mu.Lock()
				if i < len(mt.items) {
					mt.items[i].CheckpointJSON = string(cpBytes)
				}
				itemCopy := mt.items[i]
				m.mu.Unlock()
				if m.store != nil {
					_ = m.store.UpdateTransferItem(ctx, itemCopy)
				}
			}
			m.markItemStatus(mt, i, ItemCompleted, 0, "")
			continue
		}
		fileIndices = append(fileIndices, i)
	}

	if len(fileIndices) == 0 {
		return nil
	}

	workers := m.opts.MaxSubFileWorkers
	if workers > len(fileIndices) {
		workers = len(fileIndices)
	}
	if workers < 1 {
		workers = 1
	}

	jobs := make(chan int, len(fileIndices))
	for _, idx := range fileIndices {
		jobs <- idx
	}
	close(jobs)

	var (
		wg       sync.WaitGroup
		errMu    sync.Mutex
		firstErr error
	)
	runCtx, cancelWorkers := context.WithCancel(ctx)
	defer cancelWorkers()

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if runCtx.Err() != nil {
					return
				}
				err := m.transferSingleItem(runCtx, mt, idx, sp, dp, defaultPolicy)
				if err != nil {
					if errors.Is(err, context.Canceled) {
						return
					}
					m.markItemStatus(mt, idx, ItemFailed, -1, err.Error())
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
					cancelWorkers()
					return
				}
			}
		}()
	}
	wg.Wait()

	if ctx.Err() != nil {
		return ctx.Err()
	}
	return firstErr
}

func (m *Manager) transferSingleItem(
	ctx context.Context,
	mt *managedTask,
	idx int,
	sp, dp provider.FileProvider,
	defaultPolicy ConflictPolicy,
) error {
	m.mu.Lock()
	it := mt.items[idx]
	m.mu.Unlock()

	var cp ItemCheckpoint
	if it.CheckpointJSON != "" && it.CheckpointJSON != "{}" {
		_ = json.Unmarshal([]byte(it.CheckpointJSON), &cp)
	}

	// Verify source hasn't changed since checkpoint was created; if changed, reset from 0.
	if err := m.validateSourceCheckpoint(ctx, sp, &it, &cp, dp); err != nil {
		return err
	}

	// Check destination conflict for fresh items (when no resume checkpoint exists yet).
	hasResumeState := cp.LocalPartPath != "" || cp.UploadSessionID != "" || cp.S3UploadID != ""
	if !hasResumeState {
		finalDest, skip, err := m.resolveItemDestConflict(ctx, dp, it.DestPath, defaultPolicy)
		if err != nil {
			return err
		}
		if skip {
			m.markItemStatus(mt, idx, ItemSkipped, it.Size, "")
			return nil
		}
		if finalDest != it.DestPath {
			it.DestPath = finalDest
			m.updateItemRecord(mt, idx, it)
		}
		if cp.RollbackMeta == nil {
			if _, statErr := dp.Stat(ctx, it.DestPath); statErr == nil {
				if rec := m.operationRecorder(); rec != nil {
					meta, perr := rec.PrepareTransferItem(ctx, TransferItemOperation{
						TaskID:       mt.rec.ID,
						Direction:    Direction(mt.rec.Direction),
						SourceHostID: provider.HostID(mt.rec.SourceHostID),
						DestHostID:   provider.HostID(mt.rec.DestHostID),
						SourcePath:   it.SourcePath,
						DestPath:     it.DestPath,
						RelPath:      it.RelPath,
						IsDir:        false,
						Overwrite:    true,
					})
					if perr != nil {
						return perr
					}
					if meta != nil {
						cp.RollbackMeta = meta
						m.saveItemCheckpoint(mt, idx, &it, &cp)
					}
				}
			}
		}
	}

	m.markItemStatus(mt, idx, ItemRunning, -1, "")

	verify := m.shouldVerifyChecksum(mt)
	err := m.withRetry(ctx, func() error {
		var terr error
		switch {
		case dp.HostID() == provider.LocalHostID:
			terr = m.downloadItemToLocal(ctx, mt, idx, sp, &it, &cp)
		case isS3MultipartProvider(dp):
			terr = m.uploadItemToS3(ctx, mt, idx, sp, dp.(provider.MultipartUploadProvider), &it, &cp)
		case isResumableUploadProvider(dp):
			terr = m.uploadItemResumable(ctx, mt, idx, sp, dp.(provider.ResumableUploadProvider), &it, &cp)
		default:
			terr = m.transferItemStreamFallback(ctx, mt, idx, sp, dp, &it)
		}
		if terr != nil {
			return terr
		}
		if verify {
			return m.verifyItemChecksum(ctx, sp, dp, it)
		}
		return nil
	})
	if err != nil {
		return err
	}

	m.markItemStatus(mt, idx, ItemCompleted, it.Size, "")
	return nil
}

func (m *Manager) validateSourceCheckpoint(ctx context.Context, sp provider.FileProvider, it *store.TransferItemRecord, cp *ItemCheckpoint, dp provider.FileProvider) error {
	var (
		curSize int64
		curMod  int64
		curETag string
	)
	if sp.HostID() == provider.LocalHostID {
		info, err := os.Stat(it.SourcePath)
		if err != nil {
			return err
		}
		curSize = info.Size()
		curMod = info.ModTime().UnixNano()
		it.Mode = uint32(info.Mode().Perm())
	} else {
		ent, err := sp.Stat(ctx, it.SourcePath)
		if err != nil {
			return err
		}
		curSize = ent.Size
		curMod = ent.ModTime.UnixNano()
		if ent.Mode != 0 {
			it.Mode = ent.Mode
		}
		if mp, ok := sp.(provider.MultipartUploadProvider); ok {
			curETag, _ = mp.ObjectETag(ctx, it.SourcePath)
		}
	}

	changed := false
	if cp.SourceSize > 0 && cp.SourceSize != curSize {
		changed = true
	}
	if cp.SourceModTimeNs > 0 && curMod > 0 && cp.SourceModTimeNs != curMod {
		changed = true
	}
	if cp.SourceETag != "" && curETag != "" && cp.SourceETag != curETag {
		changed = true
	}

	if changed {
		// Invalidate stale partial artifacts and restart from byte 0.
		if cp.LocalPartPath != "" {
			_ = os.Remove(cp.LocalPartPath)
		}
		if cp.UploadSessionID != "" {
			if rp, ok := dp.(provider.ResumableUploadProvider); ok {
				_ = rp.AbortUpload(ctx, cp.UploadSessionID, it.DestPath)
			}
		}
		if cp.S3UploadID != "" {
			if mp, ok := dp.(provider.MultipartUploadProvider); ok {
				_ = mp.AbortMultipartUpload(ctx, it.DestPath, cp.S3UploadID)
			}
		}
		createdDir := cp.CreatedDir
		rollbackMeta := cp.RollbackMeta
		*cp = ItemCheckpoint{CreatedDir: createdDir, RollbackMeta: rollbackMeta}
		it.TransferredBytes = 0
	}

	it.Size = curSize
	it.ModTimeNs = curMod
	it.SourceETag = curETag
	cp.SourceSize = curSize
	cp.SourceModTimeNs = curMod
	cp.SourceETag = curETag
	return nil
}

func (m *Manager) downloadItemToLocal(
	ctx context.Context,
	mt *managedTask,
	idx int,
	sp provider.FileProvider,
	it *store.TransferItemRecord,
	cp *ItemCheckpoint,
) error {
	if cp.LocalPartPath == "" {
		cp.LocalPartPath = localPartPathFor(it.DestPath, mt.rec.ID)
		m.saveItemCheckpoint(mt, idx, it, cp)
	}
	err := m.downloadRemoteFileToLocal(
		ctx, mt, sp,
		it.SourcePath, it.DestPath, it.Size,
		cp.LocalPartPath, idx, it.Mode, time.Unix(0, it.ModTimeNs), false,
	)
	if err != nil {
		return err
	}
	cp.LocalPartPath = ""
	m.saveItemCheckpoint(mt, idx, it, cp)
	return nil
}

func (m *Manager) downloadRemoteFileToLocal(
	ctx context.Context,
	mt *managedTask,
	sp provider.FileProvider,
	srcPath, dstPath string,
	totalSize int64,
	partPath string,
	itemIdx int,
	mode uint32,
	modTime time.Time,
	isArchive bool,
) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	if partPath == "" {
		partPath = dstPath + ".sonar.part"
	}

	var offset int64
	if info, err := os.Stat(partPath); err == nil {
		offset = info.Size()
		if totalSize > 0 && offset > totalSize {
			_ = os.Remove(partPath)
			offset = 0
		}
	}

	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		_ = f.Close()
		return err
	}

	if totalSize == 0 || offset < totalSize {
		rc, reportedTotal, err := sp.OpenRead(ctx, srcPath, provider.ReadRange{Offset: offset})
		if err != nil {
			_ = f.Close()
			return err
		}
		if totalSize <= 0 && reportedTotal > 0 {
			totalSize = reportedTotal
		}
		reader := m.wrapThrottledReader(ctx, mt, rc)
		buf := make([]byte, 256*1024)
		for {
			if err := ctx.Err(); err != nil {
				_ = rc.Close()
				_ = f.Close()
				return err
			}
			nr, er := reader.Read(buf)
			if nr > 0 {
				nw, ew := f.Write(buf[:nr])
				if nw > 0 {
					offset += int64(nw)
					if isArchive {
						m.setArchiveProgress(mt, offset)
					} else {
						m.setItemProgress(mt, itemIdx, offset)
					}
				}
				if ew != nil {
					_ = rc.Close()
					_ = f.Close()
					return ew
				}
				if nr != nw {
					_ = rc.Close()
					_ = f.Close()
					return io.ErrShortWrite
				}
			}
			if er != nil {
				_ = rc.Close()
				if errors.Is(er, io.EOF) {
					break
				}
				_ = f.Close()
				return er
			}
		}
	}

	if err := f.Close(); err != nil {
		return err
	}
	if mode != 0 {
		_ = os.Chmod(partPath, os.FileMode(mode&0o777))
	}
	if !modTime.IsZero() && modTime.Unix() > 0 {
		_ = os.Chtimes(partPath, modTime, modTime)
	}
	if err := os.Rename(partPath, dstPath); err != nil {
		// On Windows rename fails if dstPath exists; remove and retry.
		_ = os.Remove(dstPath)
		if err2 := os.Rename(partPath, dstPath); err2 != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) uploadItemResumable(
	ctx context.Context,
	mt *managedTask,
	idx int,
	sp provider.FileProvider,
	rp provider.ResumableUploadProvider,
	it *store.TransferItemRecord,
	cp *ItemCheckpoint,
) error {
	modTime := time.Time{}
	if it.ModTimeNs > 0 {
		modTime = time.Unix(0, it.ModTimeNs)
	}
	sess, err := rp.BeginOrResumeUpload(ctx, cp.UploadSessionID, it.DestPath, it.Size, it.Mode, modTime)
	if err != nil {
		return err
	}
	cp.UploadSessionID = sess.SessionID
	cp.UploadOffset = sess.Offset
	m.saveItemCheckpoint(mt, idx, it, cp)
	m.setItemProgress(mt, idx, sess.Offset)

	offset := sess.Offset
	if offset < it.Size {
		rc, _, err := sp.OpenRead(ctx, it.SourcePath, provider.ReadRange{Offset: offset})
		if err != nil {
			return err
		}
		defer rc.Close()
		reader := m.wrapThrottledReader(ctx, mt, rc)

		chunkBuf := make([]byte, DefaultChunkSize)
		for offset < it.Size {
			if err := ctx.Err(); err != nil {
				return err
			}
			want := min(int64(len(chunkBuf)), it.Size-offset)
			n, rerr := io.ReadFull(reader, chunkBuf[:want])
			if rerr != nil && !errors.Is(rerr, io.EOF) && !errors.Is(rerr, io.ErrUnexpectedEOF) {
				return rerr
			}
			if n == 0 {
				break
			}
			newOff, err := rp.WriteUploadChunk(ctx, cp.UploadSessionID, it.DestPath, offset, bytes.NewReader(chunkBuf[:n]), int64(n))
			if err != nil {
				return err
			}
			offset = newOff
			cp.UploadOffset = offset
			m.saveItemCheckpoint(mt, idx, it, cp)
			m.setItemProgress(mt, idx, offset)
		}
	}

	if err := rp.CommitUpload(ctx, cp.UploadSessionID, it.DestPath, true, it.Mode, modTime); err != nil {
		return err
	}
	cp.UploadSessionID = ""
	cp.UploadOffset = it.Size
	m.saveItemCheckpoint(mt, idx, it, cp)
	return nil
}

func (m *Manager) uploadLocalFileResumable(
	ctx context.Context,
	mt *managedTask,
	dp provider.FileProvider,
	localPath, remotePath string,
	totalSize int64,
	mode uint32,
	modTime time.Time,
	isArchive bool,
) error {
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()

	rp, ok := dp.(provider.ResumableUploadProvider)
	if !ok {
		return dp.WriteFile(ctx, remotePath, f, time.Time{})
	}

	m.mu.Lock()
	sessID := mt.cp.ArchiveSessionID
	m.mu.Unlock()

	sess, err := rp.BeginOrResumeUpload(ctx, sessID, remotePath, totalSize, mode, modTime)
	if err != nil {
		return err
	}
	m.mu.Lock()
	mt.cp.ArchiveSessionID = sess.SessionID
	mt.cp.ArchiveOffset = sess.Offset
	cpBytes, _ := json.Marshal(mt.cp)
	mt.rec.CheckpointJSON = string(cpBytes)
	recCopy := mt.rec
	m.mu.Unlock()
	m.persistTask(recCopy)

	offset := sess.Offset
	if isArchive {
		m.setArchiveProgress(mt, offset)
	}
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return err
		}
	}
	reader := m.wrapThrottledReader(ctx, mt, f)
	chunkBuf := make([]byte, DefaultChunkSize)
	for offset < totalSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		want := min(int64(len(chunkBuf)), totalSize-offset)
		n, rerr := io.ReadFull(reader, chunkBuf[:want])
		if rerr != nil && !errors.Is(rerr, io.EOF) && !errors.Is(rerr, io.ErrUnexpectedEOF) {
			return rerr
		}
		if n == 0 {
			break
		}
		newOff, err := rp.WriteUploadChunk(ctx, sess.SessionID, remotePath, offset, bytes.NewReader(chunkBuf[:n]), int64(n))
		if err != nil {
			return err
		}
		offset = newOff
		if isArchive {
			m.setArchiveProgress(mt, offset)
		}
		m.mu.Lock()
		mt.cp.ArchiveOffset = offset
		cpBytes, _ := json.Marshal(mt.cp)
		mt.rec.CheckpointJSON = string(cpBytes)
		recCopy = mt.rec
		m.mu.Unlock()
		m.persistTask(recCopy)
	}

	if err := rp.CommitUpload(ctx, sess.SessionID, remotePath, true, mode, modTime); err != nil {
		return err
	}
	m.mu.Lock()
	mt.cp.ArchiveSessionID = ""
	mt.cp.ArchiveOffset = totalSize
	m.mu.Unlock()
	return nil
}

func (m *Manager) uploadItemToS3(
	ctx context.Context,
	mt *managedTask,
	idx int,
	sp provider.FileProvider,
	mp provider.MultipartUploadProvider,
	it *store.TransferItemRecord,
	cp *ItemCheckpoint,
) error {
	// For local files we have direct random-access ReaderAt; for remote-to-S3 we stage locally if >16 MiB.
	var (
		srcFile   *os.File
		tempStage string
		err       error
	)
	if sp.HostID() == provider.LocalHostID {
		srcFile, err = os.Open(it.SourcePath)
		if err != nil {
			return err
		}
		defer srcFile.Close()
	} else {
		// Stage small/medium remote source to memory or temp file for seekable S3 upload.
		if err := os.MkdirAll(m.opts.CacheDir, 0o755); err != nil {
			return err
		}
		tempStage = filepath.Join(m.opts.CacheDir, fmt.Sprintf(".sonar-s3stage-%s-%d", mt.rec.ID, idx))
		if err := m.downloadRemoteFileToLocal(ctx, mt, sp, it.SourcePath, tempStage, it.Size, tempStage+".part", idx, 0o600, time.Time{}, false); err != nil {
			return err
		}
		defer os.Remove(tempStage)
		srcFile, err = os.Open(tempStage)
		if err != nil {
			return err
		}
		defer srcFile.Close()
	}

	var contentType string
	if it.Size > 0 {
		hdr := make([]byte, min(it.Size, 512))
		if n, _ := srcFile.ReadAt(hdr, 0); n > 0 {
			contentType = http.DetectContentType(hdr[:n])
		}
	}

	// Small object: direct single PutObject.
	if it.Size <= DefaultS3PartSize {
		if _, err := srcFile.Seek(0, io.SeekStart); err != nil {
			return err
		}
		body := m.wrapThrottledReadSeeker(ctx, mt, srcFile)
		if err := mp.PutObjectDirect(ctx, it.DestPath, body, it.Size, contentType); err != nil {
			return err
		}
		m.setItemProgress(mt, idx, it.Size)
		return nil
	}

	// Multipart upload with persisted UploadID & completed part ETags.
	partSize := cp.S3PartSize
	if partSize <= 0 {
		partSize = max(int64(DefaultS3PartSize), (it.Size-1)/10000+1)
		cp.S3PartSize = partSize
	}
	if cp.S3UploadID == "" {
		uploadID, err := mp.StartMultipartUpload(ctx, it.DestPath, contentType)
		if err != nil {
			return err
		}
		cp.S3UploadID = uploadID
		cp.S3Parts = nil
		m.saveItemCheckpoint(mt, idx, it, cp)
	}

	completedMap := make(map[int32]provider.MultipartPart, len(cp.S3Parts))
	var doneBytes int64
	for _, p := range cp.S3Parts {
		completedMap[p.PartNumber] = p
		doneBytes += p.Size
	}
	m.setItemProgress(mt, idx, doneBytes)

	type partJob struct {
		partNumber int32
		offset     int64
		size       int64
	}
	var pending []partJob
	partNum := int32(1)
	for off := int64(0); off < it.Size; off += partSize {
		sz := min(partSize, it.Size-off)
		if _, ok := completedMap[partNum]; !ok {
			pending = append(pending, partJob{partNumber: partNum, offset: off, size: sz})
		}
		partNum++
	}

	if len(pending) > 0 {
		workers := min(m.opts.MaxS3PartWorkers, len(pending))
		jobCh := make(chan partJob, len(pending))
		for _, pj := range pending {
			jobCh <- pj
		}
		close(jobCh)

		var (
			wg       sync.WaitGroup
			cpMu     sync.Mutex
			firstErr error
		)
		partCtx, cancelParts := context.WithCancel(ctx)
		defer cancelParts()

		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for pj := range jobCh {
					if partCtx.Err() != nil {
						return
					}
					var sr io.ReadSeeker = io.NewSectionReader(srcFile, pj.offset, pj.size)
					sr = m.wrapThrottledReadSeeker(partCtx, mt, sr)
					etag, err := mp.UploadMultipartPart(partCtx, it.DestPath, cp.S3UploadID, pj.partNumber, sr, pj.size)
					if err != nil {
						cpMu.Lock()
						if firstErr == nil {
							firstErr = err
						}
						cpMu.Unlock()
						cancelParts()
						return
					}
					cpMu.Lock()
					part := provider.MultipartPart{PartNumber: pj.partNumber, ETag: etag, Size: pj.size}
					completedMap[pj.partNumber] = part
					cp.S3Parts = append(cp.S3Parts, part)
					doneBytes += pj.size
					curDone := doneBytes
					m.saveItemCheckpoint(mt, idx, it, cp)
					cpMu.Unlock()
					m.setItemProgress(mt, idx, curDone)
				}
			}()
		}
		wg.Wait()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if firstErr != nil {
			return firstErr
		}
	}

	finalParts := make([]provider.MultipartPart, 0, len(completedMap))
	for _, p := range completedMap {
		finalParts = append(finalParts, p)
	}
	sort.Slice(finalParts, func(i, j int) bool { return finalParts[i].PartNumber < finalParts[j].PartNumber })

	if err := mp.CompleteMultipartUpload(ctx, it.DestPath, cp.S3UploadID, finalParts); err != nil {
		return err
	}
	cp.S3UploadID = ""
	cp.S3Parts = nil
	m.saveItemCheckpoint(mt, idx, it, cp)
	return nil
}

func (m *Manager) transferItemStreamFallback(
	ctx context.Context,
	mt *managedTask,
	idx int,
	sp, dp provider.FileProvider,
	it *store.TransferItemRecord,
) error {
	rc, _, err := sp.OpenRead(ctx, it.SourcePath, provider.ReadRange{})
	if err != nil {
		return err
	}
	defer rc.Close()

	pr := &progressReader{
		r: m.wrapThrottledReader(ctx, mt, rc),
		onBytes: func(total int64) {
			m.setItemProgress(mt, idx, total)
		},
	}

	if safeProv, ok := dp.(provider.SafeFileProvider); ok && dp.Capabilities().SafeMutations {
		return safeProv.CreateFile(ctx, it.DestPath, pr)
	}
	if err := dp.WriteFile(ctx, it.DestPath, pr, time.Time{}); err != nil {
		return err
	}
	if metaProv, ok := dp.(provider.MetadataProvider); ok && (it.Mode != 0 || it.ModTimeNs > 0) {
		_ = metaProv.SetMetadata(ctx, it.DestPath, it.Mode, time.Unix(0, it.ModTimeNs))
	}
	return nil
}

func (m *Manager) resolveItemDestConflict(ctx context.Context, dp provider.FileProvider, dstPath string, policy ConflictPolicy) (string, bool, error) {
	_, err := dp.Stat(ctx, dstPath)
	if err != nil {
		return dstPath, false, nil
	}
	switch policy {
	case ConflictSkip:
		return "", true, nil
	case ConflictRename:
		if dp.HostID() == provider.LocalHostID {
			return uniqueLocalPath(dstPath), false, nil
		}
		dir := parentDirForProvider(dp, dstPath)
		base := baseNameForProvider(dp, dstPath)
		renamedPath, _, err := uniqueRemotePath(ctx, dp, dir, base, false)
		return renamedPath, false, err
	default:
		return dstPath, false, nil
	}
}

func (m *Manager) setTaskPhase(mt *managedTask, st Status, ph Phase) {
	m.mu.Lock()
	mt.rec.Status = string(st)
	mt.rec.Phase = string(ph)
	mt.rec.UpdatedAt = time.Now().UnixMilli()
	recCopy := mt.rec
	m.mu.Unlock()
	m.persistTask(recCopy)
	m.notify(true)
}

func (m *Manager) setArchiveProgress(mt *managedTask, transferred int64) {
	m.mu.Lock()
	mt.rec.TransferredBytes = transferred
	m.updateSpeedLocked(mt)
	m.mu.Unlock()
	m.notify(false)
}

func (m *Manager) setItemProgress(mt *managedTask, idx int, itemBytes int64) {
	m.mu.Lock()
	if idx >= 0 && idx < len(mt.items) {
		delta := itemBytes - mt.items[idx].TransferredBytes
		mt.items[idx].TransferredBytes = itemBytes
		mt.rec.TransferredBytes += delta
		if mt.rec.TransferredBytes < 0 {
			mt.rec.TransferredBytes = 0
		}
		m.updateSpeedLocked(mt)
	}
	m.mu.Unlock()
	m.notify(false)
}

func (m *Manager) updateSpeedLocked(mt *managedTask) {
	now := time.Now()
	dt := now.Sub(mt.lastSampleTime)
	if dt >= 400*time.Millisecond {
		delta := mt.rec.TransferredBytes - mt.lastSampleBytes
		if delta < 0 {
			delta = 0
		}
		inst := int64(float64(delta) / dt.Seconds())
		if mt.speedBytesPerSec == 0 {
			mt.speedBytesPerSec = inst
		} else {
			mt.speedBytesPerSec = (mt.speedBytesPerSec*3 + inst*2) / 5
		}
		mt.lastSampleTime = now
		mt.lastSampleBytes = mt.rec.TransferredBytes
	}
}

func (m *Manager) markItemStatus(mt *managedTask, idx int, st ItemStatus, finalBytes int64, errMsg string) {
	m.mu.Lock()
	if idx < 0 || idx >= len(mt.items) {
		m.mu.Unlock()
		return
	}
	prevStatus := ItemStatus(mt.items[idx].Status)
	mt.items[idx].Status = string(st)
	mt.items[idx].ErrorMsg = errMsg
	if finalBytes >= 0 {
		delta := finalBytes - mt.items[idx].TransferredBytes
		mt.items[idx].TransferredBytes = finalBytes
		mt.rec.TransferredBytes += delta
	}
	if !mt.items[idx].IsDir && (st == ItemCompleted || st == ItemSkipped) && prevStatus != ItemCompleted && prevStatus != ItemSkipped {
		mt.rec.CompletedFiles++
	}
	mt.rec.UpdatedAt = time.Now().UnixMilli()
	itCopy := mt.items[idx]
	recCopy := mt.rec
	m.mu.Unlock()

	if m.store != nil {
		_ = m.store.UpdateTransferItem(context.Background(), itCopy)
		_ = m.store.UpsertTransfer(context.Background(), recCopy)
	}
	m.notify(false)
}

func (m *Manager) updateItemRecord(mt *managedTask, idx int, it store.TransferItemRecord) {
	m.mu.Lock()
	if idx >= 0 && idx < len(mt.items) {
		mt.items[idx] = it
	}
	m.mu.Unlock()
	if m.store != nil {
		_ = m.store.UpdateTransferItem(context.Background(), it)
	}
}

func (m *Manager) saveItemCheckpoint(mt *managedTask, idx int, it *store.TransferItemRecord, cp *ItemCheckpoint) {
	b, _ := json.Marshal(cp)
	it.CheckpointJSON = string(b)
	m.mu.Lock()
	if idx >= 0 && idx < len(mt.items) {
		mt.items[idx].CheckpointJSON = it.CheckpointJSON
	}
	m.mu.Unlock()
	if m.store != nil {
		_ = m.store.UpdateTransferItem(context.Background(), *it)
	}
}

func (m *Manager) withRetry(ctx context.Context, fn func() error) error {
	var lastErr error
	for attempt := 0; attempt <= MaxRetries; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := fn()
		if err == nil {
			return nil
		}
		lastErr = err
		if isDeterministicError(err) || attempt == MaxRetries {
			return err
		}
		backoff := m.opts.RetryBaseDelay << attempt // default 1s, 2s, 4s
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return lastErr
}

var errArchiveFallback = errors.New("transfer: archive mode unavailable, fallback to per-file")

func isArchiveFallbackError(err error) bool {
	return errors.Is(err, errArchiveFallback) || errors.Is(err, provider.ErrUnsupported)
}

func isDeterministicError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) ||
		errors.Is(err, os.ErrPermission) ||
		errors.Is(err, os.ErrNotExist) ||
		errors.Is(err, provider.ErrConflict) ||
		errors.Is(err, provider.ErrUnsupported) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{
		"permission denied",
		"read-only",
		"no space left",
		"disk full",
		"access denied",
		"invalid object",
		"escapes destination",
		"no such file",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

func isResumableUploadProvider(p provider.FileProvider) bool {
	_, ok := p.(provider.ResumableUploadProvider)
	return ok && p.Capabilities().ResumableUpload
}

func isS3MultipartProvider(p provider.FileProvider) bool {
	_, ok := p.(provider.MultipartUploadProvider)
	return ok && p.Kind() == "s3"
}

func localPartPathFor(dstPath, taskID string) string {
	dir := filepath.Dir(dstPath)
	base := filepath.Base(dstPath)
	h := sha256.Sum256([]byte(taskID + ":" + dstPath))
	tag := hex.EncodeToString(h[:4])
	return filepath.Join(dir, fmt.Sprintf(".%s.%s.sonar.part", base, tag))
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func commonRemoteParent(sp provider.FileProvider, srcPaths []string) (string, []string, bool) {
	if len(srcPaths) == 0 {
		return "", nil, false
	}
	baseDir := ""
	relPaths := make([]string, 0, len(srcPaths))
	for _, raw := range srcPaths {
		var parent, name string
		if isWindowsPath(sp, raw) {
			trimmed := strings.TrimRight(raw, `\/`)
			idx := strings.LastIndexAny(trimmed, `\/`)
			if idx <= 0 {
				return "", nil, false
			}
			parent = trimmed[:idx]
			if len(parent) == 2 && parent[1] == ':' {
				parent += `\`
			}
			name = trimmed[idx+1:]
		} else {
			clean := path.Clean(raw)
			parent = path.Dir(clean)
			name = path.Base(clean)
		}
		if name == "" || name == "." || name == "/" || name == `\` {
			return "", nil, false
		}
		if baseDir == "" {
			baseDir = parent
		} else if baseDir != parent {
			return "", nil, false
		}
		relPaths = append(relPaths, name)
	}
	return baseDir, relPaths, true
}

type progressReader struct {
	r       io.Reader
	total   int64
	onBytes func(int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.total += int64(n)
		if p.onBytes != nil {
			p.onBytes(p.total)
		}
	}
	return n, err
}
