package fileops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

type opKind int

const (
	opRename opKind = iota
	opTrash
	opMkdir
	opCopy
	opBatchMove
)

// MovePair describes a single source -> destination move in a batch.
type MovePair struct {
	Src string
	Dst string
}

type undoItem struct {
	kind        opKind
	hostID      provider.HostID
	src         string
	dst         string
	moves       []MovePair
	createdDirs []string
	label       string
}

// Manager performs file operations through ProviderRegistry and maintains an undo stack.
type Manager struct {
	reg  *provider.Registry
	mu   sync.Mutex
	undo []undoItem
}

func New(reg *provider.Registry) *Manager {
	return &Manager{reg: reg}
}

func (m *Manager) pushUndo(it undoItem) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.undo = append(m.undo, it)
	if len(m.undo) > 50 {
		m.undo = m.undo[len(m.undo)-50:]
	}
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
		return dp.WriteFile(ctx, dstPath, rc, time.Time{})
	}
	if err := dp.Mkdir(ctx, dstPath); err != nil {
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
	for _, src := range paths {
		trashedPath, err := p.MoveToTrash(ctx, src)
		if err != nil {
			return len(moved), err
		}
		if trashedPath != "" {
			moved = append(moved, MovePair{Src: src, Dst: trashedPath})
		}
	}
	if len(moved) > 0 {
		m.pushUndo(undoItem{
			kind:   opBatchMove,
			hostID: hostID,
			moves:  moved,
			label:  fmt.Sprintf("Trash %d items", len(moved)),
		})
	}
	return len(moved), nil
}

// BatchMove executes multiple file moves (creating missing destination directories) as a single undoable step.
func (m *Manager) BatchMove(ctx context.Context, hostID provider.HostID, pairs []MovePair, label string) (int, error) {
	p, ok := m.reg.Get(hostID)
	if !ok {
		return 0, fmt.Errorf("unknown host: %s", hostID)
	}
	var done []MovePair
	createdDirSet := make(map[string]struct{})
	var createdDirs []string

	for _, pair := range pairs {
		dstDir := filepath.Dir(pair.Dst)
		if _, seen := createdDirSet[dstDir]; !seen {
			if _, statErr := p.Stat(ctx, dstDir); statErr != nil {
				if err := p.Mkdir(ctx, dstDir); err != nil {
					return len(done), err
				}
				createdDirSet[dstDir] = struct{}{}
				createdDirs = append(createdDirs, dstDir)
			}
		}
		if err := p.Rename(ctx, pair.Src, pair.Dst); err != nil {
			// Roll back partial moves on error.
			for i := len(done) - 1; i >= 0; i-- {
				_ = p.Rename(ctx, done[i].Dst, done[i].Src)
			}
			return 0, err
		}
		done = append(done, pair)
	}
	if len(done) > 0 {
		if label == "" {
			label = fmt.Sprintf("Organize %d files", len(done))
		}
		m.pushUndo(undoItem{
			kind:        opBatchMove,
			hostID:      hostID,
			moves:       done,
			createdDirs: createdDirs,
			label:       label,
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
	case opRename, opTrash:
		if err := p.Rename(ctx, it.dst, it.src); err != nil {
			return "", err
		}
	case opCopy, opMkdir:
		if err := p.DeletePermanent(ctx, it.dst); err != nil {
			return "", err
		}
	case opBatchMove:
		for i := len(it.moves) - 1; i >= 0; i-- {
			if err := p.Rename(ctx, it.moves[i].Dst, it.moves[i].Src); err != nil {
				return "", err
			}
		}
		// Remove newly created folders only if they are now empty.
		for i := len(it.createdDirs) - 1; i >= 0; i-- {
			if entries, err := p.ListDir(ctx, it.createdDirs[i]); err == nil && len(entries) == 0 {
				_ = p.DeletePermanent(ctx, it.createdDirs[i])
			}
		}
	}
	return it.label, nil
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
