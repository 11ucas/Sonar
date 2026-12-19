package locations

import (
	"errors"
	"strings"

	"github.com/zalando/go-keyring"
)

// NetworkCredentialService is the OS keychain service used for network share
// and mapped-drive credentials.
const NetworkCredentialService = "Sonar Network"

// CredentialStore abstracts OS credential storage for tests.
type CredentialStore interface {
	Get(service, account string) (string, error)
	Set(service, account, secret string) error
	Delete(service, account string) error
}

type keyringCredentialStore struct{}

func (keyringCredentialStore) Get(service, account string) (string, error) {
	return keyring.Get(service, account)
}

func (keyringCredentialStore) Set(service, account, secret string) error {
	return keyring.Set(service, account, secret)
}

func (keyringCredentialStore) Delete(service, account string) error {
	return keyring.Delete(service, account)
}

func credentialStoreOrDefault(store CredentialStore) CredentialStore {
	if store == nil {
		return keyringCredentialStore{}
	}
	return store
}

// SaveNetworkCredential stores a password in the OS keychain. An empty secret
// removes the stored credential.
func SaveNetworkCredential(store CredentialStore, account, secret string) error {
	account = strings.TrimSpace(account)
	if account == "" {
		return &NetworkError{Kind: NetworkErrInvalidAddress}
	}
	store = credentialStoreOrDefault(store)
	if strings.TrimSpace(secret) == "" {
		return deleteCredential(store, account)
	}
	if err := store.Set(NetworkCredentialService, account, secret); err != nil {
		return &NetworkError{Kind: NetworkErrUnknown, Detail: err.Error(), Err: err}
	}
	return nil
}

// LoadNetworkCredential loads a stored password. The bool reports whether a
// credential exists.
func LoadNetworkCredential(store CredentialStore, account string) (string, bool, error) {
	account = strings.TrimSpace(account)
	if account == "" {
		return "", false, nil
	}
	store = credentialStoreOrDefault(store)
	value, err := store.Get(NetworkCredentialService, account)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", false, nil
		}
		return "", false, &NetworkError{Kind: NetworkErrUnknown, Detail: err.Error(), Err: err}
	}
	return value, true, nil
}

// DeleteNetworkCredential removes a stored password if present.
func DeleteNetworkCredential(store CredentialStore, account string) error {
	account = strings.TrimSpace(account)
	if account == "" {
		return nil
	}
	return deleteCredential(credentialStoreOrDefault(store), account)
}

func deleteCredential(store CredentialStore, account string) error {
	err := store.Delete(NetworkCredentialService, account)
	if err == nil || errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return &NetworkError{Kind: NetworkErrUnknown, Detail: err.Error(), Err: err}
}
