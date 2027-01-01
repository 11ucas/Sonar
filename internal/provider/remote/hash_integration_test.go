package remote_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/provider/remote"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/store"
)

func TestDaemonHashEndpointEndToEnd(t *testing.T) {
	ctx := context.Background()
	serverStore, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer serverStore.Close()
	serverFS := local.New(nil)
	srv, err := daemon.NewServer(daemon.Options{
		IdentityDir: t.TempDir(),
		DisplayName: "hash-daemon",
		LocalFS:     serverFS,
		Store:       serverStore,
		Search:      search.New(serverStore),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	file := filepath.Join(t.TempDir(), "hash-me.txt")
	content := []byte("daemon content hash")
	if err := os.WriteFile(file, content, 0o644); err != nil {
		t.Fatal(err)
	}
	code, err := srv.GeneratePairingCode(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	clientID, err := daemon.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := remote.PairWithDaemon(ctx, "https://"+srv.Addr(), code, "client", clientID)
	if err != nil {
		t.Fatal(err)
	}
	dp := remote.NewDaemonProvider(cfg, clientID)
	if !dp.Capabilities().Hash {
		t.Fatalf("daemon must advertise Hash capability: %+v", dp.Capabilities())
	}
	res, err := provider.HashFile(ctx, dp, file)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	if !res.Strong() || res.Algorithm != provider.HashAlgorithmSHA256 || res.Digest != hex.EncodeToString(sum[:]) {
		t.Fatalf("unexpected daemon hash result: %+v", res)
	}
}
