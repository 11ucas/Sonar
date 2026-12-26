//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/11ucas/sonar/plugins"
	mygoaudio "github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

// TestE2ENativeAudioPreviewRoutingAndNativeShell verifies that audio files
// resolve to the built-in native player (never the retired media WebView),
// that the WAV decodes through the Go audio stack, and that the main window
// paints the native audio card with its controls.
func TestE2ENativeAudioPreviewRoutingAndNativeShell(t *testing.T) {
	root := t.TempDir()
	audioPath := filepath.Join(root, "tone.wav")
	sound := mygoaudio.NewSound(8000, 1, make([]float32, 8000))
	var wav bytes.Buffer
	if err := sound.WriteWAV(&wav); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(audioPath, wav.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{DBPath: ":memory:", DisableWatcher: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	eng.Indexer.ScanAll(context.Background())

	ent, err := eng.Registry.Local().Stat(context.Background(), audioPath)
	if err != nil {
		t.Fatal(err)
	}
	plan := eng.Preview.Resolve(ent)
	if plan.Kind != preview.KindNativeAudio || plan.PluginID != "native.audio" || plan.Editable {
		t.Fatalf("audio plan = %+v, want KindNativeAudio native.audio", plan)
	}
	if _, err := plugins.BuiltinFS.ReadFile("media/manifest.json"); err == nil {
		t.Fatal("retired media WebView plugin must not be embedded")
	}

	app := mainwin.NewApp(eng, root)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	app.OpenLocalPath(audioPath)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()

	if !tt.HasText("0:00 / 0:01") {
		t.Fatalf("expected native audio time label, texts=%v", tt.Texts())
	}
	for _, label := range []string{"Play", "Playback position", "Playback speed", "Volume"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("native audio controls missing %q, texts=%v", label, tt.Texts())
		}
	}
	if tt.HasText("Loading audio…") {
		t.Fatalf("native audio preview should finish loading, texts=%v", tt.Texts())
	}
}
