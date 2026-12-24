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

// sshHostKeyChallenge is one pending TOFU or MITM confirmation. Either
// unknown or mismatch is non-nil, never both.
type sshHostKeyChallenge struct {
	unknown  *sshprov.HostKeyUnknownError
	mismatch *sshprov.HostKeyMismatchError
}

func newSSHHostKeyChallenge(err error) *sshHostKeyChallenge {
	var unknown *sshprov.HostKeyUnknownError
	if errors.As(err, &unknown) && unknown != nil {
		return &sshHostKeyChallenge{unknown: unknown}
	}
	var mismatch *sshprov.HostKeyMismatchError
	if errors.As(err, &mismatch) && mismatch != nil {
		return &sshHostKeyChallenge{mismatch: mismatch}
	}
	return nil
}

func (c *sshHostKeyChallenge) host() string {
	if c == nil {
		return ""
	}
	if c.unknown != nil {
		return c.unknown.Host
	}
	if c.mismatch != nil {
		return c.mismatch.Host
	}
	return ""
}

func (c *sshHostKeyChallenge) addr() string {
	if c == nil {
		return ""
	}
	if c.unknown != nil {
		return c.unknown.Addr
	}
	if c.mismatch != nil {
		return c.mismatch.Addr
	}
	return ""
}

func (c *sshHostKeyChallenge) knownHostsPath() string {
	if c == nil {
		return ""
	}
	if c.unknown != nil {
		return c.unknown.KnownHostsPath
	}
	if c.mismatch != nil {
		return c.mismatch.KnownHostsPath
	}
	return ""
}

func (c *sshHostKeyChallenge) keyLine() string {
	if c == nil {
		return ""
	}
	if c.unknown != nil {
		return c.unknown.AuthorizedKeyLine
	}
	if c.mismatch != nil {
		return c.mismatch.AuthorizedKeyLine
	}
	return ""
}

func (c *sshHostKeyChallenge) isMismatch() bool {
	return c != nil && c.mismatch != nil
}

func (c *sshHostKeyChallenge) confirmRequest(a *App) *confirmRequest {
	if c == nil {
		return nil
	}
	host := c.host()
	if strings.TrimSpace(host) == "" {
		host = c.addr()
	}
	fields := make([]confirmField, 0, 6)
	if c.unknown != nil {
		fields = append(fields,
			confirmField{Label: a.t("remote.hostkey_host"), Value: c.unknown.Addr},
			confirmField{Label: a.t("remote.hostkey_key_type"), Value: c.unknown.KeyType},
			confirmField{Label: a.t("remote.hostkey_fingerprint"), Value: c.unknown.FingerprintSHA256},
			confirmField{Label: a.t("remote.hostkey_known_hosts"), Value: c.unknown.KnownHostsPath},
		)
		return &confirmRequest{
			title:       a.t("remote.hostkey_unknown_title"),
			message:     a.tf("remote.hostkey_unknown_message", host),
			fields:      fields,
			action:      a.t("remote.hostkey_trust"),
			cancel:      a.t("dialog.cancel"),
			destructive: false,
			hostKey:     true,
			hostKeyKey:  c.hostKeyKey(c.unknown.KnownHostsPath, c.unknown.Addr, c.unknown.FingerprintSHA256),
			illustration: func(c *ui.Context) {
				a.viewSSHHostKeyIllustration(c, theme.IconKey, false)
			},
		}
	}
	existing := strings.Join(c.mismatch.ExistingKeyTypes, ", ")
	fields = append(fields,
		confirmField{Label: a.t("remote.hostkey_host"), Value: c.mismatch.Addr},
		confirmField{Label: a.t("remote.hostkey_key_type"), Value: c.mismatch.KeyType},
		confirmField{Label: a.t("remote.hostkey_fingerprint"), Value: c.mismatch.FingerprintSHA256},
		confirmField{Label: a.t("remote.hostkey_known_hosts"), Value: c.mismatch.KnownHostsPath},
	)
	if existing != "" {
		fields = append(fields, confirmField{Label: a.t("remote.hostkey_previous"), Value: existing})
	}
	if c.mismatch.KnownHostsLine != "" {
		fields = append(fields, confirmField{Label: a.t("remote.hostkey_existing_line"), Value: c.mismatch.KnownHostsLine})
	}
	return &confirmRequest{
		title:       a.t("remote.hostkey_mismatch_title"),
		message:     a.tf("remote.hostkey_mismatch_message", host),
		fields:      fields,
		action:      a.t("remote.hostkey_replace"),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
		hostKey:     true,
		hostKeyKey:  c.hostKeyKey(c.mismatch.KnownHostsPath, c.mismatch.Addr, c.mismatch.FingerprintSHA256),
		illustration: func(c *ui.Context) {
			a.viewSSHHostKeyIllustration(c, theme.IconWarning, true)
		},
	}
}

func (c *sshHostKeyChallenge) hostKeyKey(knownHostsPath, addr, fingerprint string) string {
	if c == nil {
		return ""
	}
	kind := "unknown"
	if c.isMismatch() {
		kind = "mismatch"
	}
	return strings.Join([]string{kind, knownHostsPath, addr, fingerprint}, "\x00")
}

func (a *App) viewSSHHostKeyIllustration(c *ui.Context, icon *ui.SVG, danger bool) {
	p := a.palette
	accent := p.TechBlue
	if danger {
		accent = p.AccentDanger
	}
	ui.Row(c).FillWidth().Padding(10, 12).Gap(10).AlignItems(ui.Center).
		Background(accent.Alpha(0.08)).Border(1, accent.Alpha(0.22)).Radius(8).
		Children(func() {
			ui.Icon(c, icon).Size(16, 16).TextColor(accent)
			ui.Text(c, a.t("remote.ssh")).FontSize(12).FontWeight(600).TextColor(p.TextPrimary)
		})
}

// persistSSHHostKey writes the presented key after the user answered the
// challenge. Replacing is only reached through the mismatch dialog.
func (a *App) persistSSHHostKey(challenge *sshHostKeyChallenge) error {
	if challenge == nil {
		return nil
	}
	if a.eng == nil {
		return errors.New("engine is unavailable")
	}
	if challenge.isMismatch() {
		return a.eng.ReplaceSSHHostKey(challenge.knownHostsPath(), challenge.addr(), challenge.keyLine())
	}
	return a.eng.TrustSSHHostKey(challenge.knownHostsPath(), challenge.addr(), challenge.keyLine())
}

// resolveSSHHostKeyChallenge shows the confirmation dialog and, when trusted,
// writes known_hosts before the caller retries the original operation.
func (a *App) resolveSSHHostKeyChallenge(ctx context.Context, challenge *sshHostKeyChallenge, onReady func()) {
	req := challenge.confirmRequest(a)
	if req == nil {
		return
	}
	if onReady != nil {
		req.onDone = func(confirmed bool) {
			if confirmed {
				onReady()
			}
		}
	}
	if a.reuseHostKeyConfirm(req) {
		return
	}
	a.confirmThen(req, func(confirmed bool) {
		if !confirmed {
			return
		}
		if err := a.persistSSHHostKey(challenge); err != nil {
			a.statusNote = a.tf("remote.hostkey_trust_failed", err.Error())
			return
		}
		if onReady != nil {
			onReady()
		}
	})
	_ = ctx
}

// handleSSHHostKeyDirError turns a host-key failure during directory loading
// into the TOFU/MITM dialog and retries that same tab once the key is trusted.
// It reports whether the error was a host-key challenge and is now owned here.
func (a *App) handleSSHHostKeyDirError(t *Tab, hostID provider.HostID, dir string, err error) bool {
	challenge := newSSHHostKeyChallenge(err)
	if challenge == nil {
		return false
	}
	if t != nil {
		a.closeSSHHostKeyRetry(t)
		t.RemoteUnavailable = remoteUnavailableKindForError(err)
		t.ErrMsg = err.Error()
	}
	a.resolveSSHHostKeyChallenge(context.Background(), challenge, func() {
		if t == nil {
			return
		}
		a.loadDirInternal(t, hostID, dir, "")
	})
	return true
}

func (a *App) closeSSHHostKeyRetry(t *Tab) {
	if t == nil || t.remoteRetryTimer == nil {
		return
	}
	t.remoteRetryTimer.Stop()
	t.remoteRetryTimer = nil
}
