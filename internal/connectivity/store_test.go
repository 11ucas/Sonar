package connectivity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/11ucas/sonar/internal/config"
)

func TestRelayStateAndClientTokensAreAtomicPrivateFiles(t *testing.T) {
	dir := t.TempDir()
	state := HostState{
		RelayURL:  "https://relay.example.com",
		RoomID:    "AbCdEfGhIjKlMnOp",
		HostToken: "host-secret-token",
	}
	if err := saveHostState(dir, state); err != nil {
		t.Fatal(err)
	}
	got, err := LoadHostState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != state {
		t.Fatalf("host state = %+v, want %+v", got, state)
	}

	token := ClientToken{
		Token:       "client-token",
		RelayURL:    state.RelayURL,
		RoomID:      state.RoomID,
		Fingerprint: "fingerprint",
	}
	const hostID = "../unsafe/host"
	if err := SaveClientToken(dir, hostID, token); err != nil {
		t.Fatal(err)
	}
	gotToken, err := LoadClientToken(dir, hostID)
	if err != nil {
		t.Fatal(err)
	}
	if gotToken != token {
		t.Fatalf("client token = %+v, want %+v", gotToken, token)
	}

	if runtime.GOOS != "windows" {
		for _, path := range []string{
			hostStatePath(dir),
			clientTokenPath(dir, hostID),
		} {
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o600 {
				t.Fatalf("%s permissions = %o, want 600", filepath.Base(path), info.Mode().Perm())
			}
		}
	}

	if err := RemoveClientToken(dir, hostID); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadClientToken(dir, hostID); !os.IsNotExist(err) {
		t.Fatalf("expected client token removal, got %v", err)
	}
	if err := RemoveHostState(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadHostState(dir); !os.IsNotExist(err) {
		t.Fatalf("expected host state removal, got %v", err)
	}
}

func TestRelayStateMigratesLegacyBuiltInOrigin(t *testing.T) {
	dir := t.TempDir()
	legacy := "https://sonar-connect.sonar-connect-relay.workers.dev"
	state := HostState{RelayURL: legacy, RoomID: "AbCdEfGhIjKlMnOp", HostToken: "host-token"}
	rawState, _ := json.Marshal(state)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hostStatePath(dir), rawState, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadHostState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.RelayURL != config.DefaultConnectRelayURL || got.RoomID != state.RoomID || got.HostToken != state.HostToken {
		t.Fatalf("migrated host state = %+v", got)
	}

	token := ClientToken{Token: "client-token", RelayURL: legacy, RoomID: state.RoomID, Fingerprint: "fp"}
	rawToken, _ := json.Marshal(token)
	if err := os.MkdirAll(filepath.Dir(clientTokenPath(dir, "host-1")), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(clientTokenPath(dir, "host-1"), rawToken, 0o600); err != nil {
		t.Fatal(err)
	}
	gotToken, err := LoadClientToken(dir, "host-1")
	if err != nil {
		t.Fatal(err)
	}
	if gotToken.RelayURL != config.DefaultConnectRelayURL || gotToken.RoomID != token.RoomID || gotToken.Token != token.Token {
		t.Fatalf("migrated client token = %+v", gotToken)
	}
}

func TestRemoveAllClientTokensPreservesHostState(t *testing.T) {
	dir := t.TempDir()
	state := HostState{
		RelayURL:  "https://relay.example.com",
		RoomID:    "AbCdEfGhIjKlMnOp",
		HostToken: "host-secret-token",
	}
	if err := saveHostState(dir, state); err != nil {
		t.Fatal(err)
	}
	if err := SaveClientToken(dir, "first", ClientToken{Token: "one"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveClientToken(dir, "second", ClientToken{Token: "two"}); err != nil {
		t.Fatal(err)
	}

	if err := RemoveAllClientTokens(dir); err != nil {
		t.Fatal(err)
	}
	got, err := LoadHostState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != state {
		t.Fatalf("host state = %+v, want %+v", got, state)
	}
	if _, err := LoadClientToken(dir, "first"); !os.IsNotExist(err) {
		t.Fatalf("expected first client token removal, got %v", err)
	}
	if _, err := LoadClientToken(dir, "second"); !os.IsNotExist(err) {
		t.Fatalf("expected second client token removal, got %v", err)
	}
}
