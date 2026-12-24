package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"golang.org/x/crypto/ssh"
)

func TestHostFavoritesEngineLifecycle(t *testing.T) {
	eng, _ := newDeviceTestEngine(t)
	eng.Config = config.Default()
	hostID := provider.HostID("ssh-prod")

	initialized, items := eng.HostFavoritesSnapshot(hostID)
	if initialized || len(items) != 0 {
		t.Fatalf("unexpected initial host favorites: initialized=%v items=%+v", initialized, items)
	}
	eng.SetHostFavorites(hostID, true, []config.FavoriteConfig{
		{Path: "/home/ops", Kind: "home"},
		{Path: "/home/ops/Work", Kind: "custom", Label: "Work"},
	})
	initialized, items = eng.HostFavoritesSnapshot(hostID)
	if !initialized || len(items) != 2 || items[1].Label != "Work" {
		t.Fatalf("unexpected snapshot after set: initialized=%v items=%+v", initialized, items)
	}
	items[0].Path = "/mutated"
	if _, again := eng.HostFavoritesSnapshot(hostID); again[0].Path != "/home/ops" {
		t.Fatalf("snapshot did not return a copy: %+v", again)
	}

	eng.SetHostFavorites(hostID, true, nil)
	initialized, items = eng.HostFavoritesSnapshot(hostID)
	if !initialized || len(items) != 0 {
		t.Fatalf("initialized empty state not preserved: initialized=%v items=%+v", initialized, items)
	}

	eng.ClearHostFavorites(hostID)
	initialized, items = eng.HostFavoritesSnapshot(hostID)
	if initialized || len(items) != 0 {
		t.Fatalf("host favorites not cleared: initialized=%v items=%+v", initialized, items)
	}
}

func TestRemoveHostClearsHostFavorites(t *testing.T) {
	eng, _ := newDeviceTestEngine(t)
	eng.Config = config.Default()
	server := newDeviceS3Server(t)
	ctx := context.Background()
	host, session, err := eng.AddS3(ctx, s3prov.Config{
		Name:      "temp-bucket",
		Bucket:    "temp-bucket",
		Region:    "us-east-1",
		Endpoint:  server.URL,
		Manual:    true,
		PathStyle: true,
	}, &s3prov.Credentials{AccessKey: "access", SecretKey: "secret"})
	if err != nil || session {
		t.Fatalf("add S3: session=%v err=%v", session, err)
	}
	eng.SetHostFavorites(host.HostID(), true, []config.FavoriteConfig{{Path: "/", Kind: "home"}})
	if err := eng.RemoveHost(ctx, host.HostID()); err != nil {
		t.Fatal(err)
	}
	if initialized, items := eng.HostFavoritesSnapshot(host.HostID()); initialized || len(items) != 0 {
		t.Fatalf("expected host favorites cleanup after remove, got initialized=%v items=%+v", initialized, items)
	}
}

func TestUpdateSSHHostClearsFavoritesOnlyWhenRootChanges(t *testing.T) {
	eng, _ := newDeviceTestEngine(t)
	eng.Config = config.Default()
	ctx := context.Background()
	root := t.TempDir()
	addr, keyPath, stop := startDeviceSSHServer(t, root)
	defer stop()

	p, err := eng.AddSSHHost(ctx, sshprov.Config{
		Name:            "ssh-prod",
		Addr:            addr,
		User:            "sonar",
		KeyPath:         keyPath,
		RootDir:         root,
		KnownHostsPath:  filepath.Join(t.TempDir(), "known_hosts"),
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		t.Fatal(err)
	}
	hostID := p.HostID()
	seed := []config.FavoriteConfig{{Path: root + "/work", Kind: "custom", Label: "work"}}
	eng.SetHostFavorites(hostID, true, seed)

	state, err := eng.GetHostEditState(ctx, hostID)
	if err != nil {
		t.Fatal(err)
	}
	rename := *state.SSH
	rename.Name = "ssh-renamed"
	if _, err := eng.UpdateSSHHost(ctx, hostID, rename, SecretKeep); err != nil {
		t.Fatal(err)
	}
	if initialized, items := eng.HostFavoritesSnapshot(hostID); !initialized || len(items) != 1 {
		t.Fatalf("rename should preserve host favorites, got initialized=%v items=%+v", initialized, items)
	}

	newRoot := t.TempDir()
	moved := *state.SSH
	moved.RootDir = newRoot
	if _, err := eng.UpdateSSHHost(ctx, hostID, moved, SecretKeep); err != nil {
		t.Fatal(err)
	}
	if initialized, items := eng.HostFavoritesSnapshot(hostID); initialized || len(items) != 0 {
		t.Fatalf("root change should clear host favorites, got initialized=%v items=%+v", initialized, items)
	}
}

func TestUpdateS3HostClearsFavoritesOnlyWhenRootChanges(t *testing.T) {
	eng, _ := newDeviceTestEngine(t)
	eng.Config = config.Default()
	ctx := context.Background()
	server := newDeviceS3Server(t)
	original := s3prov.Config{
		Name:      "photos",
		Bucket:    "photos-bucket",
		Prefix:    "photos/",
		Region:    "us-east-1",
		Endpoint:  server.URL,
		Manual:    true,
		PathStyle: true,
	}
	p, session, err := eng.AddS3(ctx, original, &s3prov.Credentials{AccessKey: "access", SecretKey: "secret"})
	if err != nil || session {
		t.Fatalf("add S3: session=%v err=%v", session, err)
	}
	hostID := p.HostID()
	seed := []config.FavoriteConfig{{Path: "/d-2026", Kind: "custom", Label: "2026"}}
	eng.SetHostFavorites(hostID, true, seed)

	state, err := eng.GetHostEditState(ctx, hostID)
	if err != nil {
		t.Fatal(err)
	}
	renamed := *state.S3
	renamed.Name = "photos-renamed"
	if _, err := eng.UpdateS3Host(ctx, hostID, renamed, nil); err != nil {
		t.Fatal(err)
	}
	if initialized, items := eng.HostFavoritesSnapshot(hostID); !initialized || len(items) != 1 {
		t.Fatalf("rename should preserve host favorites, got initialized=%v items=%+v", initialized, items)
	}

	prefixChanged := *state.S3
	prefixChanged.Prefix = "archive/"
	if _, err := eng.UpdateS3Host(ctx, hostID, prefixChanged, nil); err != nil {
		t.Fatal(err)
	}
	if initialized, items := eng.HostFavoritesSnapshot(hostID); initialized || len(items) != 0 {
		t.Fatalf("prefix change should clear host favorites, got initialized=%v items=%+v", initialized, items)
	}

	eng.SetHostFavorites(hostID, true, seed)
	bucketChanged := *state.S3
	bucketChanged.Bucket = "other-bucket"
	if _, err := eng.UpdateS3Host(ctx, hostID, bucketChanged, nil); err != nil {
		t.Fatal(err)
	}
	if initialized, items := eng.HostFavoritesSnapshot(hostID); initialized || len(items) != 0 {
		t.Fatalf("bucket change should clear host favorites, got initialized=%v items=%+v", initialized, items)
	}
}
