package sshprov

import "fmt"

// KeyPassphraseService is the keychain service for private-key passphrases.
const KeyPassphraseService = "Sonar SSH Private Key Passphrase"

// KeyPassphraseRequiredError means the configured private key is encrypted and
// no passphrase is available from the session, keychain, or SSH agent.
type KeyPassphraseRequiredError struct {
	KeyPath string
	Host    string
}

func (e *KeyPassphraseRequiredError) Error() string {
	if e == nil {
		return "SSH private key requires a passphrase"
	}
	return fmt.Sprintf("SSH private key %s requires a passphrase", e.KeyPath)
}

// KeyPassphraseInvalidError means the supplied or saved passphrase did not
// decrypt the private key. Callers should present the prompt again.
type KeyPassphraseInvalidError struct {
	KeyPath string
	Host    string
}

func (e *KeyPassphraseInvalidError) Error() string {
	if e == nil {
		return "incorrect SSH private key passphrase"
	}
	return fmt.Sprintf("incorrect passphrase for SSH private key %s", e.KeyPath)
}
