package connectivity

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/config"
)

// HostState is the durable identity of a Sonar Connect relay room.
type HostState struct {
	RelayURL  string `json:"relayUrl"`
	RoomID    string `json:"roomId"`
	HostToken string `json:"hostToken"`
}

// ClientToken is the reconnect credential issued after a successful relay pairing.
type ClientToken struct {
	Token       string `json:"token"`
	RelayURL    string `json:"relayUrl"`
	RoomID      string `json:"roomId"`
	Fingerprint string `json:"fingerprint"`
}

func hostStatePath(identityDir string) string {
	return filepath.Join(identityDir, "sonar-connect-host.json")
}

func clientTokenPath(identityDir, hostID string) string {
	hostID = strings.NewReplacer("/", "_", "\\", "_", "..", "_").Replace(hostID)
	return filepath.Join(identityDir, "sonar-connect-clients", hostID+".json")
}

func loadJSONFile(path string, dst any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func saveJSONFile(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".sonar-connect-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// LoadHostState loads the persisted relay room identity.
func LoadHostState(identityDir string) (HostState, error) {
	var state HostState
	err := loadJSONFile(hostStatePath(identityDir), &state)
	if err == nil {
		state.RelayURL = config.MigrateConnectRelayURL(state.RelayURL)
	}
	return state, err
}

func saveHostState(identityDir string, state HostState) error {
	return saveJSONFile(hostStatePath(identityDir), state)
}

// RemoveHostState forgets the current relay room so the next connection creates a new one.
func RemoveHostState(identityDir string) error {
	err := os.Remove(hostStatePath(identityDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// LoadClientToken reads a relay reconnect token without consulting SQLite or config.toml.
func LoadClientToken(identityDir, hostID string) (ClientToken, error) {
	var token ClientToken
	err := loadJSONFile(clientTokenPath(identityDir, hostID), &token)
	if err == nil {
		token.RelayURL = config.MigrateConnectRelayURL(token.RelayURL)
	}
	return token, err
}

// SaveClientToken atomically stores a relay reconnect token with 0600 permissions.
func SaveClientToken(identityDir, hostID string, token ClientToken) error {
	return saveJSONFile(clientTokenPath(identityDir, hostID), token)
}

// RemoveClientToken deletes a stored relay token.
func RemoveClientToken(identityDir, hostID string) error {
	err := os.Remove(clientTokenPath(identityDir, hostID))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// RemoveAllClientTokens deletes reconnect credentials issued to this device as
// a relay client. Host state and trusted inbound peers are intentionally kept.
func RemoveAllClientTokens(identityDir string) error {
	err := os.RemoveAll(filepath.Join(identityDir, "sonar-connect-clients"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
