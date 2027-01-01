package sshprov

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/zalando/go-keyring"
)

var ErrSecretNotFound = errors.New("secret not found")

// SecretStore abstracts OS credential storage so tests can use an in-memory
// implementation and headless environments can degrade to session memory.
type SecretStore interface {
	Get(service, user string) (string, error)
	Set(service, user, value string) error
	Delete(service, user string) error
}

// KeyringSecretStore stores secrets in the platform keychain through go-keyring.
type KeyringSecretStore struct{}

func (KeyringSecretStore) Get(service, user string) (string, error) {
	value, err := keyring.Get(service, user)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrSecretNotFound
	}
	return value, err
}

func (KeyringSecretStore) Set(service, user, value string) error {
	return keyring.Set(service, user, value)
}

func (KeyringSecretStore) Delete(service, user string) error {
	err := keyring.Delete(service, user)
	if errors.Is(err, keyring.ErrNotFound) {
		return ErrSecretNotFound
	}
	return err
}

// MemorySecretStore is an in-memory session store. Tests inject it to avoid
// touching the developer's real keychain.
type MemorySecretStore struct {
	mu   sync.RWMutex
	data map[string]map[string]string
}

func NewMemorySecretStore() *MemorySecretStore {
	return &MemorySecretStore{data: make(map[string]map[string]string)}
}

func (s *MemorySecretStore) Get(service, user string) (string, error) {
	if s == nil {
		return "", ErrSecretNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if values, ok := s.data[service]; ok {
		if value, ok := values[user]; ok {
			return value, nil
		}
	}
	return "", ErrSecretNotFound
}

func (s *MemorySecretStore) Set(service, user, value string) error {
	if s == nil {
		return ErrSecretNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		s.data = make(map[string]map[string]string)
	}
	if s.data[service] == nil {
		s.data[service] = make(map[string]string)
	}
	s.data[service][user] = value
	return nil
}

func (s *MemorySecretStore) Delete(service, user string) error {
	if s == nil {
		return ErrSecretNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	values, ok := s.data[service]
	if !ok {
		return ErrSecretNotFound
	}
	delete(values, user)
	return nil
}

// SecretNameForKey returns the keychain account used for a private-key
// passphrase. Sharing by canonical key path means one saved passphrase also
// unlocks other hosts that reuse the same key.
func SecretNameForKey(keyPath string) string {
	keyPath = strings.TrimSpace(keyPath)
	if keyPath == "" {
		return ""
	}
	return keyPath
}

func secretLookup(store SecretStore, service, user string) (string, error) {
	if store == nil || service == "" || user == "" {
		return "", ErrSecretNotFound
	}
	value, err := store.Get(service, user)
	if errors.Is(err, ErrSecretNotFound) || errors.Is(err, keyring.ErrNotFound) {
		return "", ErrSecretNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read credential from keychain: %w", err)
	}
	if value == "" {
		return "", ErrSecretNotFound
	}
	return value, nil
}
