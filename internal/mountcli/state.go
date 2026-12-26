package mountcli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const mountStateVersion = 1

// MountState is the per-user runtime record for one active mount.
type MountState struct {
	Version    int       `json:"version"`
	Mountpoint string    `json:"mountpoint"`
	Device     string    `json:"device"`
	HostID     string    `json:"hostId"`
	Root       string    `json:"root"`
	PID        int       `json:"pid"`
	Token      string    `json:"token,omitempty"`
	StartedAt  time.Time `json:"startedAt"`
}

func canonicalMountpoint(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("mountpoint is required")
	}
	if strings.ContainsRune(raw, 0) {
		return "", errors.New("mountpoint contains NUL")
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func stateFile(dir, mountpoint string) (string, error) {
	mp, err := canonicalMountpoint(mountpoint)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(mp))
	return filepath.Join(dir, hex.EncodeToString(sum[:16])+".json"), nil
}

// SaveState writes a mount state atomically with owner-only permissions.
func SaveState(dir string, st *MountState) error {
	if st == nil {
		return errors.New("nil mount state")
	}
	mp, err := canonicalMountpoint(st.Mountpoint)
	if err != nil {
		return err
	}
	st.Mountpoint = mp
	if st.Version == 0 {
		st.Version = mountStateVersion
	}
	if dir == "" {
		return errors.New("mount state directory is required")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	target, err := stateFile(dir, mp)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_ = tmp.Chmod(0o600)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// LoadState reads the state record for one mountpoint.
func LoadState(dir, mountpoint string) (MountState, error) {
	var st MountState
	if dir == "" {
		return st, errors.New("mount state directory is required")
	}
	target, err := stateFile(dir, mountpoint)
	if err != nil {
		return st, err
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, fmt.Errorf("read mount state: %w", err)
	}
	if st.Version > mountStateVersion {
		return st, fmt.Errorf("mount state version %d is newer than supported %d", st.Version, mountStateVersion)
	}
	return st, nil
}

// RemoveState deletes the state record for one mountpoint.
func RemoveState(dir, mountpoint string) error {
	if dir == "" {
		return errors.New("mount state directory is required")
	}
	target, err := stateFile(dir, mountpoint)
	if err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ListStates returns all readable mount state records sorted by mountpoint.
func ListStates(dir string) ([]MountState, error) {
	if dir == "" {
		return nil, errors.New("mount state directory is required")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var states []MountState
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var st MountState
		if err := json.Unmarshal(data, &st); err != nil {
			continue
		}
		if st.Version > mountStateVersion {
			continue
		}
		states = append(states, st)
	}
	sort.Slice(states, func(i, j int) bool { return states[i].Mountpoint < states[j].Mountpoint })
	return states, nil
}
