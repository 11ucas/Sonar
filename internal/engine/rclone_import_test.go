package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/rcloneconf"
	"github.com/11ucas/sonar/internal/store"
	"github.com/zalando/go-keyring"
)

func obscured(t *testing.T, value string) string {
	t.Helper()
	encoded, err := rcloneconf.Obscure(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func writeTempRcloneConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rclone.conf")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPreviewRcloneImportMapsSupportsSkipsAndDeduplicates(t *testing.T) {
	eng, _ := newDeviceTestEngine(t)
	ctx := context.Background()
	existing := config.NetworkHost{
		HostID:        "webdav-existing",
		Protocol:      config.NetworkProtocolWebDAV,
		Name:          "existing-dav",
		Address:       "https://dav.example/files",
		Username:      "alice",
		AuthMethod:    config.NetworkAuthPassword,
		CredentialRef: "webdav-existing",
	}.Normalize()
	rawExisting, _ := json.Marshal(existing)
	if err := eng.Store.UpsertHost(ctx, store.HostRecord{
		ID: existing.HostID, Name: existing.Name, Kind: "webdav", Endpoint: existing.Address, ConfigJSON: string(rawExisting),
	}); err != nil {
		t.Fatal(err)
	}

	davPass := obscured(t, "dav-secret")
	s3Secret := obscured(t, "r2-secret")
	smbPass := obscured(t, "smb-secret")
	path := writeTempRcloneConfig(t, `
[good-dav]
type = webdav
url = https://dav.example/good
user = alice
pass = `+davPass+`

[good-s3]
type = s3
provider = Cloudflare
endpoint = https://acct.r2.cloudflarestorage.com
bucket = photos
access_key_id = ak-r2
secret_access_key = `+s3Secret+`

[good-sftp]
type = sftp
host = nas.local
user = bob
key_file = ~/.ssh/id_ed25519

[good-smb]
type = smb
host = 192.168.1.9
user = carol
domain = CORP
share = team
pass = `+smbPass+`

[drive]
type = drive

[no-bucket]
type = s3
provider = AWS

[dup-a]
type = webdav
url = https://dav.example/dup
user = x

[dup-b]
type = webdav
url = https://dav.example/dup
user = y

[existing-dav]
type = webdav
url = https://dav.example/other

[alias]
type = webdav
url = https://dav.example/files
user = alice
`)

	preview, err := eng.PreviewRcloneImport(path)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Path != path || len(preview.Items) != 10 || preview.Supported != 5 || preview.Skipped != 5 {
		t.Fatalf("unexpected preview summary: %+v", preview)
	}
	items := map[string]RcloneImportItem{}
	for _, item := range preview.Items {
		items[item.Remote] = item
	}
	for _, name := range []string{"good-dav", "good-s3", "good-sftp", "good-smb", "dup-a"} {
		if !items[name].Supported || items[name].Reason != "" || items[name].Protocol == "" || items[name].Address == "" {
			t.Fatalf("%s should be supported: %+v", name, items[name])
		}
	}
	if items["good-sftp"].Protocol != "ssh" || items["good-s3"].Protocol != "s3" ||
		items["good-s3"].Address != "photos · https://acct.r2.cloudflarestorage.com" {
		t.Fatalf("unexpected protocol/address metadata: %+v", items)
	}
	if drive := items["drive"]; drive.Supported || drive.Reason != rcloneconf.ReasonUnsupportedType || drive.Detail != "drive" {
		t.Fatalf("expected drive skip: %+v", drive)
	}
	if nb := items["no-bucket"]; nb.Supported || nb.Reason != rcloneconf.ReasonMissingField || nb.Detail != "bucket" {
		t.Fatalf("expected missing bucket skip: %+v", nb)
	}
	for _, name := range []string{"dup-b", "existing-dav", "alias"} {
		item := items[name]
		if item.Supported || item.Reason != rcloneconf.ReasonDuplicate || !item.Duplicate || item.Detail == "" {
			t.Fatalf("expected duplicate skip for %s: %+v", name, item)
		}
	}
	if items["dup-b"].Detail != "dup-a" || items["existing-dav"].Detail != "existing-dav" || items["alias"].Detail != "existing-dav" {
		t.Fatalf("unexpected duplicate source details: %+v %+v %+v", items["dup-b"], items["existing-dav"], items["alias"])
	}

	rawPreview, _ := json.Marshal(preview)
	for _, secret := range []string{"dav-secret", "r2-secret", "smb-secret", davPass, s3Secret, smbPass} {
		if strings.Contains(string(rawPreview), secret) {
			t.Fatalf("preview leaked secret %q: %s", secret, rawPreview)
		}
	}
}

func TestApplyRcloneImportCreatesDevicesStoresKeychainAndContinuesOnFailure(t *testing.T) {
	eng, st := newDeviceTestEngine(t)
	secrets := sshprov.NewMemorySecretStore()
	eng.SetNetworkSecretStore(secrets)
	ctx := context.Background()

	auth := &testDAVAuth{user: "alice", pass: "dav-secret"}
	davServer := newEngineTestWebDAVServer(t, auth)
	badServer := newEngineTestWebDAVServer(t, &testDAVAuth{user: "alice", pass: "other-secret"})
	s3Server := newDeviceS3Server(t)

	davPass := obscured(t, "dav-secret")
	badPass := obscured(t, "wrong-password")
	s3Secret := obscured(t, "s3-secret")
	content := `
[bad-dav]
type = webdav
url = ` + badServer.URL + `/dav
user = alice
pass = ` + badPass + `

[drive]
type = drive

[good-dav]
type = webdav
url = ` + davServer.URL + `/dav
user = alice
pass = ` + davPass + `

[good-s3]
type = s3
provider = Other
endpoint = ` + s3Server.URL + `
region = us-east-1
bucket = photos
prefix = camera/
access_key_id = ak-s3
secret_access_key = ` + s3Secret + `
force_path_style = true
`
	path := writeTempRcloneConfig(t, content)

	result, err := eng.ApplyRcloneImport(ctx, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 2 || result.Failed != 1 || result.Skipped != 1 || len(result.Items) != 4 {
		t.Fatalf("unexpected apply summary: %+v", result)
	}
	if result.Items[0].Remote != "bad-dav" || result.Items[0].Status != "failed" || result.Items[0].Error == "" {
		t.Fatalf("expected bad-dav failure: %+v", result.Items[0])
	}
	if result.Items[1].Remote != "drive" || result.Items[1].Status != "skipped" || result.Items[1].Reason != rcloneconf.ReasonUnsupportedType {
		t.Fatalf("expected drive skipped: %+v", result.Items[1])
	}
	if result.Items[2].Remote != "good-dav" || result.Items[2].Status != "imported" || result.Items[2].HostID == "" || result.Items[2].SessionOnly {
		t.Fatalf("expected good-dav imported: %+v", result.Items[2])
	}
	if result.Items[3].Remote != "good-s3" || result.Items[3].Status != "imported" || result.Items[3].HostID == "" || result.Items[3].SessionOnly {
		t.Fatalf("expected good-s3 imported: %+v", result.Items[3])
	}

	rawResult, _ := json.Marshal(result)
	for _, secret := range []string{"dav-secret", "wrong-password", "s3-secret", davPass, badPass, s3Secret} {
		if strings.Contains(string(rawResult), secret) {
			t.Fatalf("apply result leaked secret %q: %s", secret, rawResult)
		}
	}

	records, err := st.ListHosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byKind := map[string]store.HostRecord{}
	for _, rec := range records {
		byKind[rec.Kind] = rec
		for _, secret := range []string{"dav-secret", "s3-secret", "wrong-password"} {
			if strings.Contains(rec.ConfigJSON, secret) {
				t.Fatalf("persisted config leaked secret %q: %s", secret, rec.ConfigJSON)
			}
		}
	}
	davRecord, ok := byKind["webdav"]
	if !ok || davRecord.ID != result.Items[2].HostID {
		t.Fatalf("missing webdav record: %+v", records)
	}
	rawCreds, err := secrets.Get(NetworkCredentialService, davRecord.ID)
	if err != nil {
		t.Fatal(err)
	}
	var davCreds config.NetworkCredentials
	if err := json.Unmarshal([]byte(rawCreds), &davCreds); err != nil || davCreds.Password != "dav-secret" {
		t.Fatalf("webdav keychain creds = %+v err=%v", davCreds, err)
	}
	if p, ok := eng.Registry.Get(provider.HostID(davRecord.ID)); !ok || !p.Online() {
		t.Fatalf("expected imported WebDAV provider registered and online")
	}

	s3Record, ok := byKind["s3"]
	if !ok || s3Record.ID != result.Items[3].HostID {
		t.Fatalf("missing s3 record: %+v", records)
	}
	rawS3Creds, err := keyring.Get(s3CredentialService, s3Record.ID)
	if err != nil {
		t.Fatal(err)
	}
	var s3Creds struct {
		AccessKey string
		SecretKey string
	}
	if err := json.Unmarshal([]byte(rawS3Creds), &s3Creds); err != nil || s3Creds.AccessKey != "ak-s3" || s3Creds.SecretKey != "s3-secret" {
		t.Fatalf("s3 keychain creds = %+v err=%v", s3Creds, err)
	}

	// The source rclone.conf is never modified.
	after, err := os.ReadFile(path)
	if err != nil || string(after) != content {
		t.Fatalf("rclone.conf changed during import")
	}

	// A second preview now reports the imported devices as duplicates while
	// the failed remote remains importable.
	preview, err := eng.PreviewRcloneImport(path)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Supported != 1 {
		t.Fatalf("expected only the failed remote to remain available, got %+v", preview)
	}
	for _, item := range preview.Items {
		switch item.Remote {
		case "bad-dav":
			if !item.Supported {
				t.Fatalf("expected failed remote available again: %+v", item)
			}
		case "good-dav", "good-s3":
			if item.Supported || item.Reason != rcloneconf.ReasonDuplicate {
				t.Fatalf("expected %s duplicate after import: %+v", item.Remote, item)
			}
		}
	}

	// Selection restricts apply to the requested remote and reports unknown names.
	selected, err := eng.ApplyRcloneImport(ctx, path, []string{"bad-dav"})
	if err != nil {
		t.Fatal(err)
	}
	if len(selected.Items) != 1 || selected.Items[0].Remote != "bad-dav" || selected.Items[0].Status != "failed" || selected.Failed != 1 {
		t.Fatalf("unexpected selection result: %+v", selected)
	}
	if _, err := eng.ApplyRcloneImport(ctx, path, []string{"missing-remote"}); err == nil {
		t.Fatal("expected unknown selection error")
	}
}
