package mainwin

import (
	"context"
	"errors"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// sshPassphrasePrompt is one pending private-key passphrase request. The
// optional connect closure resumes the exact operation that hit the error.
type sshPassphrasePrompt struct {
	KeyPath string
	Host    string
	Value   string
	Persist bool
	Error   string
	Busy    bool
	Focus   bool

	request     *confirmRequest
	onSubmit    func(passphrase string, persist bool) error
	onSucceeded func()
}

func newSSHPassphraseRequiredError(err error) *sshprov.KeyPassphraseRequiredError {
	var required *sshprov.KeyPassphraseRequiredError
	if errors.As(err, &required) {
		return required
	}
	return nil
}

func newSSHPassphraseInvalidError(err error) *sshprov.KeyPassphraseInvalidError {
	var invalid *sshprov.KeyPassphraseInvalidError
	if errors.As(err, &invalid) {
		return invalid
	}
	return nil
}

// handleSSHAuthPrompt handles passphrase-required and passphrase-invalid
// errors. It returns true when the error is now owned by the prompt.
func (a *App) handleSSHAuthPrompt(err error, onSubmit func(passphrase string, persist bool) error, onSucceeded func()) bool {
	required := newSSHPassphraseRequiredError(err)
	invalid := newSSHPassphraseInvalidError(err)
	if required == nil && invalid == nil {
		return false
	}
	keyPath, host := "", ""
	initialError := ""
	if required != nil {
		keyPath, host = required.KeyPath, required.Host
	}
	if invalid != nil {
		keyPath, host = invalid.KeyPath, invalid.Host
		initialError = a.t("remote.key_passphrase_invalid")
	}
	a.openSSHPassphrasePrompt(&sshPassphrasePrompt{
		KeyPath:     keyPath,
		Host:        host,
		Error:       initialError,
		Focus:       true,
		onSubmit:    onSubmit,
		onSucceeded: onSucceeded,
	})
	return true
}

// openSSHPassphrasePrompt shows the Liquid Glass passphrase dialog. Only the
// user's first prompt in a batch gets focus; later prompts focus when the
// previous one resolves.
func (a *App) openSSHPassphrasePrompt(prompt *sshPassphrasePrompt) {
	if prompt == nil {
		return
	}
	req := &confirmRequest{
		title:   a.t("remote.key_passphrase_title"),
		message: a.tf("remote.key_passphrase_message", prompt.KeyPath),
		detail:  prompt.Host,
		action:  a.t("remote.key_passphrase_connect"),
		cancel:  a.t("dialog.cancel"),
		field: &confirmFieldSpec{
			label:       a.t("remote.key_passphrase"),
			placeholder: a.t("remote.key_passphrase_ph"),
			password:    true,
			checkbox:    a.t("remote.key_passphrase_save_keychain"),
			value:       &prompt.Value,
			persist:     &prompt.Persist,
			error:       &prompt.Error,
			focus:       &prompt.Focus,
			busy:        &prompt.Busy,
		},
		illustration: func(c *ui.Context) {
			a.viewSSHHostKeyIllustration(c, theme.IconKey, false)
		},
		onSubmitField: func() bool {
			return a.submitSSHPassphrasePrompt(prompt)
		},
		manualResolve: true,
	}
	prompt.request = req
	a.confirmThen(req, nil)
}

func (a *App) submitSSHPassphrasePrompt(prompt *sshPassphrasePrompt) bool {
	if prompt == nil || prompt.Busy {
		return false
	}
	if strings.TrimSpace(prompt.Value) == "" {
		prompt.Error = a.t("remote.key_passphrase_required")
		return false
	}
	passphrase := prompt.Value
	persist := prompt.Persist
	prompt.Busy = true
	prompt.Error = ""
	go func() {
		err := prompt.onSubmit(passphrase, persist)
		finish := func() {
			prompt.Busy = false
			if err != nil {
				if invalid := newSSHPassphraseInvalidError(err); invalid != nil {
					prompt.Error = a.t("remote.key_passphrase_invalid")
				} else {
					prompt.Error = err.Error()
				}
				prompt.Focus = true
				if a.win != nil {
					a.win.Invalidate()
				}
				return
			}
			// Persistence is owned by the onSubmit closure: add/edit retries
			// save after the host connects, and saved-host retries save after
			// reopening the session.
			if prompt.onSucceeded != nil {
				prompt.onSucceeded()
			}
			a.resolveConfirm(prompt.request, true)
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
	return true
}

// applyAddHostKeyPassphrase records the passphrase for the add/edit retry.
// Keychain persistence happens after a successful connection, so an
// unavailable keychain never blocks an otherwise valid login.
func (a *App) applyAddHostKeyPassphrase(passphrase string, persist bool) error {
	a.addHostSSHKeyPassphrase = passphrase
	a.addHostSSHKeyPersist = persist
	return nil
}

func (a *App) persistAddHostKeyPassphrase() {
	if strings.TrimSpace(a.addHostSSHKeyPassphrase) == "" || !a.addHostSSHKeyPersist {
		return
	}
	keyPath := strings.TrimSpace(a.addHostSSHKey)
	if keyPath == "" {
		return
	}
	if err := a.eng.SaveSSHKeyPassphrase(keyPath, a.addHostSSHKeyPassphrase); err != nil {
		a.statusNote = a.tf("remote.key_passphrase_save_failed", err.Error())
		a.addHostSSHKeyPersist = false
		return
	}
	a.addHostSSHKeyPersist = false
}

// retrySavedSSHHostWithPassphrase reopens the temporary connection after a
// passphrase prompt. The caller resumes the blocked directory reload on the UI
// thread once this returns nil.
func (a *App) retrySavedSSHHostWithPassphrase(hostID provider.HostID, passphrase string, persist bool) error {
	if a.eng == nil || a.eng.Registry == nil {
		return errors.New("engine is unavailable")
	}
	active, ok := a.eng.Registry.Get(hostID)
	if !ok {
		return errors.New("SSH host is unavailable")
	}
	sp, ok := active.(*sshprov.Provider)
	if !ok {
		return errors.New("SSH host is unavailable")
	}
	sp.SetSessionPassphrase(passphrase)
	_ = sp.ResetConnection()
	if err := sp.Connect(context.Background()); err != nil {
		return err
	}
	if persist {
		if keyPath := strings.TrimSpace(sp.Config().KeyPath); keyPath != "" {
			if err := a.eng.SaveSSHKeyPassphrase(keyPath, passphrase); err != nil {
				a.statusNote = a.tf("remote.key_passphrase_save_failed", err.Error())
			}
		}
	}
	return nil
}

func (a *App) handleSSHPassphraseDirError(t *Tab, hostID provider.HostID, dir string, err error) bool {
	if a.eng == nil || a.eng.Registry == nil {
		return false
	}
	if _, ok := a.eng.Registry.Get(hostID); !ok {
		return false
	}
	return a.handleSSHAuthPrompt(err, func(passphrase string, persist bool) error {
		return a.retrySavedSSHHostWithPassphrase(hostID, passphrase, persist)
	}, func() {
		if t != nil {
			a.loadDirInternal(t, hostID, dir, "")
		}
	})
}
