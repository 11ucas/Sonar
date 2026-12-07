package connectivity

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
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
