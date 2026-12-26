package preview

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/plugins"
)

func TestNativeVideoResolutionAndStreamURL(t *testing.T) {
	tmp := t.TempDir()
	videoPath := filepath.Join(tmp, "clip.mp4")
	if err := os.WriteFile(videoPath, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	audioPath := filepath.Join(tmp, "track.mp3")
	if err := os.WriteFile(audioPath, []byte("ID3fakeaudiodata"), 0o644); err != nil {
		t.Fatal(err)
	}
	imagePath := filepath.Join(tmp, "photo.png")
	if err := os.WriteFile(imagePath, []byte{0x89, 'P', 'N', 'G', 0, 1}, 0o644); err != nil {
		t.Fatal(err)
	}

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()

	ent, err := reg.Local().Stat(context.Background(), videoPath)
	if err != nil {
		t.Fatal(err)
	}
	plan := mgr.Resolve(ent)
	if plan.Kind != KindNativeVideo || plan.PluginID != "native.video" || plan.Token == "" {
		t.Fatalf("video plan = %+v, want KindNativeVideo with token", plan)
	}
	if !strings.HasPrefix(plan.StreamURL, mgr.BaseURL()+"/api/file/stream?") || !strings.Contains(plan.StreamURL, "file="+plan.Token) {
		t.Fatalf("unexpected video stream URL %q", plan.StreamURL)
	}
	if !IsVideoEntry(ent) {
		t.Fatal("IsVideoEntry(mp4) = false")
	}

	// The authenticated loopback stream supports full and Range requests.
	resp, err := http.Get(plan.StreamURL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "0123456789" {
		t.Fatalf("full stream = status %d body %q", resp.StatusCode, body)
	}
	req, _ := http.NewRequest(http.MethodGet, plan.StreamURL, nil)
	req.Header.Set("Range", "bytes=2-5")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(body) != "2345" {
		t.Fatalf("range stream = status %d body %q", resp.StatusCode, body)
	}

	// Images are handled by the native image preview (upgraded in mainwin);
	// audio is handled natively by the built-in Go player for every host.
	imgEnt, err := reg.Local().Stat(context.Background(), imagePath)
	if err != nil {
		t.Fatal(err)
	}
	if got := mgr.Resolve(imgEnt); got.Kind != KindNative || got.PluginID != "" {
		t.Fatalf("image plan = %+v, want KindNative for native image upgrade", got)
	}
	audioEnt, err := reg.Local().Stat(context.Background(), audioPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := mgr.Resolve(audioEnt); got.Kind != KindNativeAudio || got.PluginID != "native.audio" || got.Editable {
		t.Fatalf("audio plan = %+v, want native.audio", got)
	}
	if !IsAudioEntry(audioEnt) || !IsAudioEntry(provider.Entry{Path: audioPath, Name: "track.m4a", Ext: ".m4a"}) {
		t.Fatal("IsAudioEntry should claim audio extensions")
	}
	if IsAudioEntry(provider.Entry{Path: videoPath, Name: "clip.mp4", Ext: ".mp4", MimeType: "video/mp4"}) {
		t.Fatal("IsAudioEntry must not claim video entries")
	}

	// A video MIME from sniffing routes natively even without a known extension.
	mimeEnt := provider.Entry{HostID: provider.LocalHostID, Path: filepath.Join(tmp, "mystery.bin"), Name: "mystery.bin", Ext: ".bin", MimeType: "video/mp4"}
	if got := mgr.Resolve(mimeEnt); got.Kind != KindNativeVideo {
		t.Fatalf("sniffed video plan = %+v, want KindNativeVideo", got)
	}
	audioMimeEnt := provider.Entry{HostID: provider.LocalHostID, Path: filepath.Join(tmp, "mystery.bin"), Name: "mystery.bin", Ext: ".bin", MimeType: "audio/mpeg"}
	if got := mgr.Resolve(audioMimeEnt); got.Kind != KindNativeAudio || got.PluginID != "native.audio" {
		t.Fatalf("sniffed audio plan = %+v, want KindNativeAudio", got)
	}
	if _, err := plugins.BuiltinFS.ReadFile("media/manifest.json"); err == nil {
		t.Fatal("retired media WebView plugin must not be embedded")
	}
}
