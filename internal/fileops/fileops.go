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

	"github.com/smart-finder/smart-finder/internal/provider"
)

type opKind int

const (
	opRename opKind = iota
	opTrash
	opMkdir
	opCopy
)

type undoItem struct {
	kind   opKind
	hostID provider.HostID
	src    string
	dst    string
	label  string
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
