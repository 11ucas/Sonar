package config

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNetworkHostJSONRoundTripNormalizationAndNoSecrets(t *testing.T) {
	host := NetworkHost{
		HostID:        " webdav-nas ",
		Protocol:      " WebDAV ",
		Name:          "  Team Drive  ",
		Address:       " https://dav.example.com/files ",
		RootDir:       " /team ",
		Username:      " alice ",
		AuthMethod:    " Token ",
		CredentialRef: "",
	}.Normalize()
	if host.Protocol != NetworkProtocolWebDAV || host.Name != "Team Drive" ||
		host.Address != "https://dav.example.com/files" || host.Username != "alice" ||
		host.AuthMethod != NetworkAuthToken || host.CredentialRef != "webdav-nas" {
		t.Fatalf("unexpected normalized host: %+v", host)
	}
	data, err := json.Marshal(host)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, forbidden := range []string{"password", "bearerToken", "domain", "keyPassphrase"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("persisted NetworkHost JSON must not contain secret field %q: %s", forbidden, text)
		}
	}
	var decoded NetworkHost
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded != host {
		t.Fatalf("round trip mismatch: got %+v want %+v", decoded, host)
	}
}

func TestNetworkProtocolAliasesAndDefaults(t *testing.T) {
	sftp := NetworkHost{Protocol: " SFTP ", HostID: "ssh-box", Address: "host.example", Username: "u"}.Normalize()
	if sftp.Protocol != NetworkProtocolSSH {
		t.Fatalf("SFTP should normalize to shared SSH kind, got %q", sftp.Protocol)
	}
	if sftp.AuthMethod != NetworkAuthPassword || sftp.Name != "host.example" || sftp.CredentialRef != "ssh-box" {
		t.Fatalf("unexpected SSH defaults: %+v", sftp)
	}
	key := NetworkHost{Protocol: "ssh", Address: "host.example", Username: "u", KeyPath: "~/.ssh/id_ed25519"}.Normalize()
	if key.AuthMethod != NetworkAuthKey {
		t.Fatalf("expected key auth default, got %q", key.AuthMethod)
	}
	smb := NetworkHost{Protocol: "smb", Address: "nas.local", Share: "team"}.Normalize()
	if smb.Name != "team" || smb.AuthMethod != NetworkAuthPassword {
		t.Fatalf("unexpected SMB defaults: %+v", smb)
	}
}

func TestNetworkHostValidateErrorsAreActionable(t *testing.T) {
	cases := []struct {
		name string
		host NetworkHost
		want string
	}{
		{"missing protocol", NetworkHost{Address: "host"}, "protocol"},
		{"ssh missing address", NetworkHost{Protocol: "ssh", Username: "u"}, "SSH address"},
		{"ssh missing user", NetworkHost{Protocol: "ssh", Address: "host"}, "SSH username"},
		{"smb missing address", NetworkHost{Protocol: "smb", Share: "team"}, "SMB address"},
		{"smb url scheme", NetworkHost{Protocol: "smb", Address: "smb://host", Share: "team"}, "host or host:port"},
		{"smb missing share", NetworkHost{Protocol: "smb", Address: "host"}, "SMB share"},
		{"smb bad share", NetworkHost{Protocol: "smb", Address: "host", Share: "bad/share"}, "path separators"},
		{"smb root traversal", NetworkHost{Protocol: "smb", Address: "host", Share: "team", RootDir: "/a/../b"}, "'..'"},
		{"port range", NetworkHost{Protocol: "smb", Address: "host", Share: "team", Port: 70000}, "port"},
		{"webdav missing url", NetworkHost{Protocol: "webdav"}, "WebDAV URL"},
		{"webdav bad scheme", NetworkHost{Protocol: "webdav", Address: "ftp://dav.example"}, "http:// or https://"},
		{"webdav embedded creds", NetworkHost{Protocol: "webdav", Address: "https://u:p@dav.example"}, "must not contain"},
		{"webdav root traversal", NetworkHost{Protocol: "webdav", Address: "https://dav.example", RootDir: "/a/../b"}, "'..'"},
		{"unsupported protocol", NetworkHost{Protocol: "dropbox", Address: "x"}, "unsupported"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.host.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate() error = %v, want substring %q", err, tc.want)
			}
		})
	}
	if err := (NetworkHost{Protocol: "smb", Address: "192.168.1.10", Port: 445, Share: "team", RootDir: "/docs"}).Validate(); err != nil {
		t.Fatalf("valid SMB config rejected: %v", err)
	}
	if err := (NetworkHost{Protocol: "webdav", Address: "https://dav.example.com/files", RootDir: "/"}).Validate(); err != nil {
		t.Fatalf("valid WebDAV config rejected: %v", err)
	}
	if err := (NetworkHost{Protocol: "ssh", Address: "127.0.0.1", Port: 22, Username: "ops"}).Validate(); err != nil {
		t.Fatalf("valid SSH config rejected: %v", err)
	}
}

func TestNetworkCredentialsSerializationAndValidation(t *testing.T) {
	creds := NetworkCredentials{Password: "pw", KeyPassphrase: "pp", Domain: "CORP", BearerToken: "token"}
	if creds.Empty() || !creds.HasSecret() {
		t.Fatalf("unexpected credential predicates: empty=%v hasSecret=%v", creds.Empty(), creds.HasSecret())
	}
	data, err := json.Marshal(creds)
	if err != nil {
		t.Fatal(err)
	}
	var decoded NetworkCredentials
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded != creds {
		t.Fatalf("credentials round trip mismatch: got %+v want %+v", decoded, creds)
	}
	if !(NetworkCredentials{}).Empty() || (NetworkCredentials{}).HasSecret() {
		t.Fatal("zero credentials should be empty and have no secret")
	}
	host := NetworkHost{Protocol: "webdav", Address: "https://dav.example", AuthMethod: NetworkAuthToken}.Normalize()
	if err := ValidateNetworkCredentials(host, NetworkCredentials{}); err == nil || !strings.Contains(err.Error(), "bearer token") {
		t.Fatalf("expected bearer token validation error, got %v", err)
	}
	if err := ValidateNetworkCredentials(host, NetworkCredentials{BearerToken: "t"}); err != nil {
		t.Fatalf("valid bearer token rejected: %v", err)
	}
}

func TestMigrateLegacySSHConfigLossless(t *testing.T) {
	legacy := map[string]any{
		"hostId":    "ssh-prod",
		"name":      "prod",
		"addr":      "10.0.0.5:2222",
		"user":      "ops",
		"keyPath":   "~/.ssh/id_ed25519",
		"password":  "legacy-secret",
		"proxyJump": "bastion",
		"rootDir":   "/srv/app",
		"hostOS":    "Linux",
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	host, creds, err := MigrateLegacySSHConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if host.Protocol != NetworkProtocolSSH || host.HostID != "ssh-prod" || host.Name != "prod" ||
		host.Address != "10.0.0.5" || host.Port != 2222 || host.Username != "ops" ||
		host.KeyPath != "~/.ssh/id_ed25519" || host.ProxyJump != "bastion" ||
		host.RootDir != "/srv/app" || host.HostOS != "Linux" ||
		host.AuthMethod != NetworkAuthKey || host.CredentialRef != "ssh-prod" {
		t.Fatalf("legacy migration mismatch: %+v", host)
	}
	if creds.Password != "legacy-secret" || creds.Empty() {
		t.Fatalf("legacy password not extracted: %+v", creds)
	}
	if got := JoinNetworkAddress(host.Address, host.Port, 22); got != "10.0.0.5:2222" {
		t.Fatalf("legacy address not preserved: %q", got)
	}
	data, err := json.Marshal(host)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "legacy-secret") {
		t.Fatalf("migrated host leaked password: %s", data)
	}

	noPortRaw, _ := json.Marshal(map[string]any{
		"hostId": "ssh-bare", "name": "bare", "addr": "nas.local", "user": "ops",
		"password": "",
	})
	bare, bareCreds, err := MigrateLegacySSHConfig(noPortRaw)
	if err != nil {
		t.Fatal(err)
	}
	if bare.Address != "nas.local" || bare.Port != 22 || bare.AuthMethod != NetworkAuthPassword {
		t.Fatalf("bare legacy SSH migration mismatch: %+v", bare)
	}
	if bareCreds.Password != "" || !bareCreds.Empty() {
		t.Fatalf("expected empty legacy password, got %+v", bareCreds)
	}
	if _, _, err := MigrateLegacySSHConfig([]byte(`{"name":"missing-addr"}`)); err == nil {
		t.Fatal("expected migration error for legacy record without address")
	}
}

func TestSplitAndJoinNetworkAddress(t *testing.T) {
	cases := []struct {
		raw      string
		wantHost string
		wantPort int
		joined   string
	}{
		{"10.0.0.5:2222", "10.0.0.5", 2222, "10.0.0.5:2222"},
		{"nas.local", "nas.local", 22, "nas.local:22"},
		{"[2001:db8::1]:2200", "2001:db8::1", 2200, "[2001:db8::1]:2200"},
		{"2001:db8::1", "2001:db8::1", 22, "[2001:db8::1]:22"},
	}
	for _, tc := range cases {
		host, port := SplitNetworkAddress(tc.raw, 22)
		if host != tc.wantHost || port != tc.wantPort {
			t.Fatalf("SplitNetworkAddress(%q) = %q,%d want %q,%d", tc.raw, host, port, tc.wantHost, tc.wantPort)
		}
		if got := JoinNetworkAddress(host, port, 22); got != tc.joined {
			t.Fatalf("JoinNetworkAddress(%q,%d) = %q want %q", host, port, got, tc.joined)
		}
	}
}
