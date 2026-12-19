package fileops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
)

type opKind int

const (
	opRename opKind = iota
	opTrash
	opMkdir
	opCopy
	opBatchMove
	opBatchCopy
	opCustom
)

// MovePair describes a single source -> destination move in a batch.
type MovePair struct {
	Src       string
	Dst       string
	Overwrite bool // when true, safely MoveToTrash an existing Dst before renaming Src -> Dst
}

type undoItem struct {
	kind         opKind
	hostID       provider.HostID
	src          string
	dst          string
	moves        []MovePair
	replaced     []MovePair // Src=original Dst path, Dst=trashedPath for safe-overwritten items
	trashedPaths []string
	createdDirs  []string
	undoFn       func(context.Context) error
	label        string
}

// Manager performs file operations through ProviderRegistry and maintains an undo stack.
type Manager struct {
	reg              *provider.Registry
	mu               sync.Mutex
	undo             []undoItem
	compressInFlight map[string]bool
	trashRecorder    func(ctx context.Context, originalPath, trashedPath string)
	trashForgetter   func(ctx context.Context, trashedPaths []string)

	jobMu        sync.Mutex
	jobs         map[string]*localJob
	jobOrder     []string
	jobNextID    uint64
	jobListeners map[uint64]func()
	nextJobSubID uint64
	lastJobNote  time.Time
}

func New(reg *provider.Registry) *Manager {
	return &Manager{reg: reg}
}

// SetTrashRecorder installs a callback invoked after items are moved to Trash so
// original-location metadata can be persisted for later Put Back.
func (m *Manager) SetTrashRecorder(fn func(ctx context.Context, originalPath, trashedPath string)) {
	m.mu.Lock()
	m.trashRecorder = fn
	m.mu.Unlock()
}

// SetTrashForgetter installs a callback invoked when trashed items are restored
// through Undo so stale restore records can be removed.
func (m *Manager) SetTrashForgetter(fn func(ctx context.Context, trashedPaths []string)) {
	m.mu.Lock()
	m.trashForgetter = fn
	m.mu.Unlock()
}

func (m *Manager) recordTrash(ctx context.Context, originalPath, trashedPath string) {
	m.mu.Lock()
	fn := m.trashRecorder
	m.mu.Unlock()
	if fn != nil && trashedPath != "" {
		fn(ctx, originalPath, trashedPath)
	}
}

func (m *Manager) forgetTrash(ctx context.Context, trashedPaths ...string) {
	m.mu.Lock()
	fn := m.trashForgetter
	m.mu.Unlock()
	filtered := make([]string, 0, len(trashedPaths))
	for _, p := range trashedPaths {
		if p != "" {
			filtered = append(filtered, p)
		}
	}
	if fn != nil && len(filtered) > 0 {
		fn(ctx, filtered)
	}
}

func (m *Manager) pushUndo(it undoItem) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.undo = append(m.undo, it)
	if len(m.undo) > 50 {
		m.undo = m.undo[len(m.undo)-50:]
	}
}

// PushUndoAction adds an external operation to the shared undo stack so ⌘Z
// preserves the user's chronological operation order across file and metadata edits.
func (m *Manager) PushUndoAction(hostID provider.HostID, label string, undoFn func(context.Context) error) {
	if undoFn == nil {
		return
	}
	m.pushUndo(undoItem{kind: opCustom, hostID: hostID, undoFn: undoFn, label: label})
}

func (m *Manager) CanUndo() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.undo) > 0
}

func (m *Manager) Rename(ctx context.Context, hostID provider.HostID, oldPath, newPath string) error {
	p, ok := m.reg.Get(hostID)
	if !ok {
		return fmt.Errorf("unknown host: %s", hostID)
	}
	if oldPath != newPath {
		if _, err := p.Stat(ctx, newPath); err == nil {
			return provider.ErrConflict
		}
	}
	if err := p.Rename(ctx, oldPath, newPath); err != nil {
		return err
	}
	m.pushUndo(undoItem{
		kind:   opRename,
		hostID: hostID,
		src:    oldPath,
		dst:    newPath,
		label:  "Rename " + filepath.Base(oldPath),
	})
	return nil
}

func (m *Manager) Move(ctx context.Context, hostID provider.HostID, srcPath, dstDir string) (string, error) {
	dstPath := filepath.Join(dstDir, filepath.Base(srcPath))
	if err := m.Rename(ctx, hostID, srcPath, dstPath); err != nil {
		return "", err
	}
	return dstPath, nil
}

func (m *Manager) Copy(ctx context.Context, hostID provider.HostID, srcPath, dstPath string) error {
	p, ok := m.reg.Get(hostID)
	if !ok {
		return fmt.Errorf("unknown host: %s", hostID)
	}
	if err := p.Copy(ctx, srcPath, dstPath); err != nil {
		return err
	}
	m.pushUndo(undoItem{
		kind:   opCopy,
		hostID: hostID,
		src:    srcPath,
		dst:    dstPath,
		label:  "Copy " + filepath.Base(srcPath),
	})
	return nil
}

// CrossHostCopy streams a file or directory recursively between any two registered hosts
// (e.g. local <-> remote daemon <-> SSH server).
func (m *Manager) CrossHostCopy(ctx context.Context, srcHost provider.HostID, srcPath string, dstHost provider.HostID, dstPath string) error {
	if srcHost == dstHost {
		return m.Copy(ctx, srcHost, srcPath, dstPath)
	}
	sp, ok := m.reg.Get(srcHost)
	if !ok {
		return fmt.Errorf("unknown source host: %s", srcHost)
	}
	dp, ok := m.reg.Get(dstHost)
	if !ok {
		return fmt.Errorf("unknown destination host: %s", dstHost)
	}
	if sp.Capabilities().AndroidShare || dp.Capabilities().AndroidShare {
		return m.TransferSharedFile(ctx, srcHost, srcPath, dstHost, dstPath, nil)
	}
	if err := streamCopyRecursive(ctx, sp, srcPath, dp, dstPath); err != nil {
		return err
	}
	m.pushUndo(undoItem{
		kind:   opCopy,
		hostID: dstHost,
		src:    srcPath,
		dst:    dstPath,
		label:  fmt.Sprintf("Transfer %s -> @%s", filepath.Base(srcPath), dstHost),
	})
	return nil
}

func streamCopyRecursive(ctx context.Context, sp provider.FileProvider, srcPath string, dp provider.FileProvider, dstPath string) error {
	st, err := sp.Stat(ctx, srcPath)
	if err != nil {
		return err
	}
	if !st.IsDir {
		rc, _, err := sp.OpenRead(ctx, srcPath, provider.ReadRange{})
		if err != nil {
			return err
		}
		defer rc.Close()
		if err := dp.WriteFile(ctx, dstPath, rc, time.Time{}); err != nil {
			return err
		}
		return copyNativeTags(ctx, sp, dp, srcPath, dstPath)
	}
	if err := dp.Mkdir(ctx, dstPath); err != nil {
		return err
	}
	if err := copyNativeTags(ctx, sp, dp, srcPath, dstPath); err != nil {
		return err
	}
	children, err := sp.ListDir(ctx, srcPath)
	if err != nil {
		return err
	}
	for _, ch := range children {
		if err := streamCopyRecursive(ctx, sp, ch.Path, dp, filepath.Join(dstPath, ch.Name)); err != nil {
			return err
		}
	}
	return nil
}

func copyNativeTags(ctx context.Context, sp, dp provider.FileProvider, srcPath, dstPath string) error {
	if !sp.Capabilities().NativeTags || !dp.Capabilities().NativeTags {
		return nil
	}
	srcTags, ok := sp.(provider.NativeTagProvider)
	dstTags, ok2 := dp.(provider.NativeTagProvider)
	if !ok || !ok2 {
		return nil
	}
	tags, err := srcTags.ReadNativeTags(ctx, srcPath)
	if err != nil {
		return nil
	}
	if err := dstTags.WriteNativeTags(ctx, dstPath, tags); err != nil {
		return fmt.Errorf("copy Finder tags: %w", err)
	}
	return nil
}

func (m *Manager) Mkdir(ctx context.Context, hostID provider.HostID, dirPath string) error {
	p, ok := m.reg.Get(hostID)
	if !ok {
		return fmt.Errorf("unknown host: %s", hostID)
	}
	if err := p.Mkdir(ctx, dirPath); err != nil {
		return err
	}
	m.pushUndo(undoItem{
		kind:   opMkdir,
		hostID: hostID,
		dst:    dirPath,
		label:  "New folder " + filepath.Base(dirPath),
	})
	return nil
}

func (m *Manager) CreateFile(ctx context.Context, hostID provider.HostID, filePath string) error {
	p, ok := m.reg.Get(hostID)
	if !ok {
		return fmt.Errorf("unknown host: %s", hostID)
	}
	if err := p.WriteFile(ctx, filePath, bytes.NewReader(nil), time.Time{}); err != nil {
		return err
	}
	m.pushUndo(undoItem{
		kind:   opCopy, // undo deletes the newly created file
		hostID: hostID,
		dst:    filePath,
		label:  "New file " + filepath.Base(filePath),
	})
	return nil
}

func (m *Manager) Trash(ctx context.Context, hostID provider.HostID, path string) error {
	p, ok := m.reg.Get(hostID)
	if !ok {
		return fmt.Errorf("unknown host: %s", hostID)
	}
	trashedPath, err := p.MoveToTrash(ctx, path)
	if err != nil {
		return err
	}
	if trashedPath != "" {
		m.recordTrash(ctx, path, trashedPath)
		m.pushUndo(undoItem{
			kind:   opTrash,
			hostID: hostID,
			src:    path,
			dst:    trashedPath,
			label:  "Trash " + filepath.Base(path),
		})
	}
	return nil
}

// BatchTrash moves multiple files to Trash as a single compound undoable operation.
func (m *Manager) BatchTrash(ctx context.Context, hostID provider.HostID, paths []string) (int, error) {
	if len(paths) == 0 {
		return 0, nil
	}
	if len(paths) == 1 {
		if err := m.Trash(ctx, hostID, paths[0]); err != nil {
			return 0, err
		}
		return 1, nil
	}
	p, ok := m.reg.Get(hostID)
	if !ok {
		return 0, fmt.Errorf("unknown host: %s", hostID)
	}
	var moved []MovePair
	var trashedPaths []string
	for _, src := range paths {
		trashedPath, err := p.MoveToTrash(ctx, src)
		if err != nil {
			return len(moved), err
		}
		if trashedPath != "" {
			m.recordTrash(ctx, src, trashedPath)
			moved = append(moved, MovePair{Src: src, Dst: trashedPath})
			trashedPaths = append(trashedPaths, trashedPath)
		}
	}
	if len(moved) > 0 {
		m.pushUndo(undoItem{
			kind:         opBatchMove,
			hostID:       hostID,
			moves:        moved,
			trashedPaths: trashedPaths,
			label:        fmt.Sprintf("Trash %d items", len(moved)),
		})
	}
	return len(moved), nil
}

// BatchMove executes multiple file moves (creating missing destination directories) as a single undoable step.
// For any pair with Overwrite=true whose Dst already exists, the existing Dst is safely moved to Trash first
// and restored automatically on error rollback or Undo.
func (m *Manager) BatchMove(ctx context.Context, hostID provider.HostID, pairs []MovePair, label string) (int, error) {
	p, ok := m.reg.Get(hostID)
	if !ok {
		return 0, fmt.Errorf("unknown host: %s", hostID)
	}
	var done []MovePair
	var replaced []MovePair
	createdDirSet := make(map[string]struct{})
	var createdDirs []string

	rollback := func() {
		for i := len(done) - 1; i >= 0; i-- {
			_ = p.Rename(ctx, done[i].Dst, done[i].Src)
		}
		for i := len(replaced) - 1; i >= 0; i-- {
			if replaced[i].Dst != "" {
				_ = p.Rename(ctx, replaced[i].Dst, replaced[i].Src)
			}
		}
		for i := len(createdDirs) - 1; i >= 0; i-- {
			if entries, err := p.ListDir(ctx, createdDirs[i]); err == nil && len(entries) == 0 {
				_ = p.DeletePermanent(ctx, createdDirs[i])
			}
		}
	}

	for _, pair := range pairs {
		dstDir := filepath.Dir(pair.Dst)
		if _, seen := createdDirSet[dstDir]; !seen {
			if _, statErr := p.Stat(ctx, dstDir); statErr != nil {
				if err := p.Mkdir(ctx, dstDir); err != nil {
					rollback()
					return 0, err
				}
				createdDirSet[dstDir] = struct{}{}
				createdDirs = append(createdDirs, dstDir)
			}
		}
		if pair.Overwrite {
			if _, statErr := p.Stat(ctx, pair.Dst); statErr == nil {
				trashedPath, trashErr := p.MoveToTrash(ctx, pair.Dst)
				if trashErr != nil {
					rollback()
					return 0, trashErr
				}
				if trashedPath != "" {
					replaced = append(replaced, MovePair{Src: pair.Dst, Dst: trashedPath})
				}
			}
		}
		if err := p.Rename(ctx, pair.Src, pair.Dst); err != nil {
			rollback()
			return 0, err
		}
		done = append(done, pair)
	}
	if len(done) > 0 {
		var trashedPaths []string
		for _, rep := range replaced {
			m.recordTrash(ctx, rep.Src, rep.Dst)
			if rep.Dst != "" {
				trashedPaths = append(trashedPaths, rep.Dst)
			}
		}
		if label == "" {
			label = fmt.Sprintf("Move %d files", len(done))
		}
		m.pushUndo(undoItem{
			kind:         opBatchMove,
			hostID:       hostID,
			moves:        done,
			replaced:     replaced,
			trashedPaths: trashedPaths,
			createdDirs:  createdDirs,
			label:        label,
		})
	}
	return len(done), nil
}

// Undo reverses the most recent undoable file operation.
func (m *Manager) Undo(ctx context.Context) (string, error) {
	m.mu.Lock()
	if len(m.undo) == 0 {
		m.mu.Unlock()
		return "", errors.New("nothing to undo")
	}
	it := m.undo[len(m.undo)-1]
	m.undo = m.undo[:len(m.undo)-1]
	m.mu.Unlock()

	p, ok := m.reg.Get(it.hostID)
	if !ok {
		return "", fmt.Errorf("unknown host: %s", it.hostID)
	}
	switch it.kind {
	case opCustom:
		if it.undoFn != nil {
			if err := it.undoFn(ctx); err != nil {
				return "", err
			}
		}
	case opRename, opTrash:
		if err := p.Rename(ctx, it.dst, it.src); err != nil {
			return "", err
		}
		if it.kind == opTrash {
			m.forgetTrash(ctx, it.dst)
		}
	case opCopy, opMkdir:
		if err := p.DeletePermanent(ctx, it.dst); err != nil {
			return "", err
		}
	case opBatchCopy:
		for i := len(it.moves) - 1; i >= 0; i-- {
			if err := p.DeletePermanent(ctx, it.moves[i].Dst); err != nil {
				return "", err
			}
		}
		for i := len(it.replaced) - 1; i >= 0; i-- {
			if it.replaced[i].Dst != "" {
				if err := p.Rename(ctx, it.replaced[i].Dst, it.replaced[i].Src); err != nil {
					return "", err
				}
			}
		}
		for i := len(it.createdDirs) - 1; i >= 0; i-- {
			if entries, err := p.ListDir(ctx, it.createdDirs[i]); err == nil && len(entries) == 0 {
				_ = p.DeletePermanent(ctx, it.createdDirs[i])
			}
		}
	case opBatchMove:
		for i := len(it.moves) - 1; i >= 0; i-- {
			if err := p.Rename(ctx, it.moves[i].Dst, it.moves[i].Src); err != nil {
				return "", err
			}
		}
		for i := len(it.replaced) - 1; i >= 0; i-- {
			if it.replaced[i].Dst != "" {
				if err := p.Rename(ctx, it.replaced[i].Dst, it.replaced[i].Src); err != nil {
					return "", err
				}
			}
		}
		m.forgetTrash(ctx, it.trashedPaths...)
		// Remove newly created folders only if they are now empty.
		for i := len(it.createdDirs) - 1; i >= 0; i-- {
			if entries, err := p.ListDir(ctx, it.createdDirs[i]); err == nil && len(entries) == 0 {
				_ = p.DeletePermanent(ctx, it.createdDirs[i])
			}
		}
	}
	return it.label, nil
}

// OpenInTerminalWithApp launches the configured default terminal application (if any)
// or falls back to OpenInTerminal at dir.
func OpenInTerminalWithApp(dir string, customCmd string, appCfg config.DefaultAppConfig) error {
	if appCfg.IsConfigured() {
		if runtime.GOOS == "darwin" {
			if p := strings.TrimSpace(appCfg.Path); p != "" {
				return exec.Command("open", "-a", p, dir).Start()
			}
			if id := strings.TrimSpace(appCfg.ID); id != "" {
				return exec.Command("open", "-b", id, dir).Start()
			}
			if name := strings.TrimSpace(appCfg.Name); name != "" {
				return exec.Command("open", "-a", name, dir).Start()
			}
		} else if p := strings.TrimSpace(appCfg.Path); p != "" {
			return exec.Command(p, dir).Start()
		}
	}
	return OpenInTerminal(dir, customCmd)
}

// OpenInTerminal launches the OS terminal at the given local directory.
func OpenInTerminal(dir string, customCmd string) error {
	if customCmd != "" {
		return exec.Command("sh", "-c", customCmd+" "+shellQuote(dir)).Start()
	}
	if runtime.GOOS == "darwin" {
		return exec.Command("open", "-a", "Terminal", dir).Start()
	}
	// Linux: probe common desktop terminal emulators.
	candidates := [][]string{
		{"x-terminal-emulator", "--working-directory", dir},
		{"kitty", "--directory", dir},
		{"alacritty", "--working-directory", dir},
		{"wezterm", "start", "--cwd", dir},
		{"gnome-terminal", "--working-directory=" + dir},
		{"konsole", "--workdir", dir},
		{"xterm", "-e", "cd " + shellQuote(dir) + " && exec $SHELL"},
	}
	for _, cmd := range candidates {
		if _, err := exec.LookPath(cmd[0]); err == nil {
			return exec.Command(cmd[0], cmd[1:]...).Start()
		}
	}
	return errors.New("no supported terminal emulator found; configure terminal_cmd in config.toml")
}

func shellQuote(s string) string {
	out := "'"
	for _, r := range s {
		if r == '\'' {
			out += "'\\''"
		} else {
			out += string(r)
		}
	}
	return out + "'"
}
