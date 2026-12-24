package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/store"
)

const sshPasswordService = "Sonar SSH Password"

// SetSSHSecretStore overrides platform keychain access for SSH credentials.
// Tests use this to keep the host keychain untouched.
func (e *Engine) SetSSHSecretStore(store sshprov.SecretStore) {
	e.mu.Lock()
	e.sshSecretStore = store
	e.mu.Unlock()
}

func (e *Engine) sshSecrets() sshprov.SecretStore {
	e.mu.RLock()
	store := e.sshSecretStore
	e.mu.RUnlock()
	if store != nil {
		return store
	}
	return sshprov.KeyringSecretStore{}
}

// SSHSecretStore exposes the configured store for UI passphrase prompts.
func (e *Engine) SSHSecretStore() sshprov.SecretStore {
	return e.sshSecrets()
}

// SSHPasswordSessionOnly reports whether hostID's password is currently held
// only in memory because the OS keychain was unavailable.
func (e *Engine) SSHPasswordSessionOnly(hostID provider.HostID) bool {
	key := strings.TrimSpace(string(hostID))
	if key == "" {
		return false
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.sessionSSHPassword[key] != ""
}

// SaveSSHKeyPassphrase stores a private-key passphrase in the configured
// secret store. Callers should only invoke it when the user opted in.
func (e *Engine) SaveSSHKeyPassphrase(keyPath, passphrase string) error {
	keyPath = strings.TrimSpace(keyPath)
	if keyPath == "" || passphrase == "" {
		return fmt.Errorf("key path and passphrase are required")
	}
	if err := e.sshSecrets().Set(sshprov.KeyPassphraseService, sshprov.SecretNameForKey(keyPath), passphrase); err != nil {
		return fmt.Errorf("save SSH key passphrase in keychain: %w", err)
	}
	return nil
}

func (e *Engine) loadSSHPassword(hostID string) string {
	e.mu.RLock()
	session := e.sessionSSHPassword[strings.TrimSpace(hostID)]
	e.mu.RUnlock()
	if session != "" {
		return session
	}
	value, err := e.sshSecrets().Get(sshPasswordService, hostID)
	if err != nil {
		return ""
	}
	return value
}

func (e *Engine) saveSSHPassword(hostID, password string) error {
	hostID = strings.TrimSpace(hostID)
	if hostID == "" {
		return fmt.Errorf("SSH host ID is required")
	}
	if password == "" {
		return e.deleteSSHPassword(hostID)
	}
	if err := e.sshSecrets().Set(sshPasswordService, hostID, password); err != nil {
		e.mu.Lock()
		if e.sessionSSHPassword == nil {
			e.sessionSSHPassword = make(map[string]string)
		}
		e.sessionSSHPassword[hostID] = password
		e.mu.Unlock()
		return fmt.Errorf("save SSH password in keychain: %w", err)
	}
	e.mu.Lock()
	delete(e.sessionSSHPassword, hostID)
	e.mu.Unlock()
	return nil
}

func (e *Engine) deleteSSHPassword(hostID string) error {
	hostID = strings.TrimSpace(hostID)
	if hostID == "" {
		return nil
	}
	e.mu.Lock()
	delete(e.sessionSSHPassword, hostID)
	e.mu.Unlock()
	err := e.sshSecrets().Delete(sshPasswordService, hostID)
	if err != nil && !errors.Is(err, sshprov.ErrSecretNotFound) {
		return fmt.Errorf("remove SSH password from keychain: %w", err)
	}
	return nil
}

// sshConfigForConnection resolves a saved host for dialing. Legacy plaintext
// passwords are kept as a fallback when the keychain cannot store the migrated
// value, so older databases keep connecting in headless environments.
func (e *Engine) sshConfigForConnection(ctx context.Context, cfg sshprov.Config) sshprov.Config {
	cfg.SecretStore = e.sshSecrets()
	hostID := strings.TrimSpace(cfg.HostID)
	if hostID == "" {
		return cfg
	}
	if saved := e.loadSSHPassword(hostID); saved != "" {
		cfg.Password = saved
		return cfg
	}
	legacy := strings.TrimSpace(cfg.Password)
	if legacy == "" {
		return cfg
	}
	if err := e.saveSSHPassword(hostID, legacy); err == nil {
		e.clearLegacySSHPassword(ctx, hostID)
	}
	return cfg
}

// prepareSSHConfig copies an in-memory config to its persisted form: no
// plaintext password and no runtime-only callbacks.
func prepareSSHConfig(cfg sshprov.Config) sshprov.Config {
	cfg.Password = ""
	cfg.KeyPassphrase = ""
	cfg.SecretStore = nil
	cfg.HostKeyCallback = nil
	return cfg
}

// persistSSHConfig stores cfg and its optional password. A nil password means
// "keep the existing keychain entry"; callers that clear a password pass an
// empty string explicitly via clearSSHSecret.
func (e *Engine) persistSSHConfig(ctx context.Context, record store.HostRecord, cfg sshprov.Config, password *string) error {
	hostID := strings.TrimSpace(cfg.HostID)
	if hostID == "" {
		return fmt.Errorf("SSH host ID is required")
	}
	if password != nil {
		if err := e.saveSSHPassword(hostID, *password); err != nil {
			if *password == "" {
				return err
			}
		}
	}
	saved := prepareSSHConfig(cfg)
	data, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	record.ID = hostID
	record.Name = saved.Name
	record.Kind = "ssh"
	record.Endpoint = saved.Addr
	record.ConfigJSON = string(data)
	return e.Store.UpsertHost(ctx, record)
}

func (e *Engine) clearLegacySSHPassword(ctx context.Context, hostID string) {
	record, ok, err := e.findHostRecord(ctx, provider.HostID(hostID))
	if err != nil || !ok {
		return
	}
	var cfg sshprov.Config
	if json.Unmarshal([]byte(record.ConfigJSON), &cfg) != nil || cfg.Password == "" {
		return
	}
	cfg.Password = ""
	data, err := json.Marshal(cfg)
	if err != nil {
		return
	}
	record.ConfigJSON = string(data)
	_ = e.Store.UpsertHost(ctx, record)
}
