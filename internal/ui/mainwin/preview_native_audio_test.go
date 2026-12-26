package mainwin

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	mygoaudio "github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

type fakeNativeAudioPlayer struct {
	playing        bool
	ended          bool
	duration       time.Duration
	position       time.Duration
	lastSeek       time.Duration
	rate           float64
	volume         float64
	preservedPitch bool
	buffered       float32
	err            error
	closed         bool
	plays          int
	pauses         int
}

func newFakeNativeAudio() *fakeNativeAudioPlayer {
	return &fakeNativeAudioPlayer{duration: 2 * time.Minute, rate: 1, volume: 1, buffered: 1}
}

func (f *fakeNativeAudioPlayer) Playing() bool           { return f.playing }
func (f *fakeNativeAudioPlayer) Ended() bool             { return f.ended }
func (f *fakeNativeAudioPlayer) Duration() time.Duration { return f.duration }
func (f *fakeNativeAudioPlayer) Position() time.Duration { return f.position }
func (f *fakeNativeAudioPlayer) Play()                   { f.playing = true; f.ended = false; f.plays++ }
func (f *fakeNativeAudioPlayer) Pause()                  { f.playing = false; f.pauses++ }
func (f *fakeNativeAudioPlayer) Seek(d time.Duration) {
	f.position = d
	f.lastSeek = d
	f.ended = false
}
func (f *fakeNativeAudioPlayer) SetRate(r float64)         { f.rate = r; f.preservedPitch = r != 1 }
func (f *fakeNativeAudioPlayer) SetVolume(v float64)       { f.volume = v }
func (f *fakeNativeAudioPlayer) BufferedFraction() float32 { return f.buffered }
func (f *fakeNativeAudioPlayer) Err() error                { return f.err }
func (f *fakeNativeAudioPlayer) Close()                    { f.closed = true; f.playing = false }

func TestNativeAudioLocalPreviewControlsSessionPrefsAndInspector(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	audioPath := filepath.Join(tmp, "song.mp3")
	if err := os.WriteFile(audioPath, []byte("ID3fake-audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	var players []*fakeNativeAudioPlayer
	app.audioOpenFn = func(ent provider.Entry) (nativeAudioPlayer, error) {
		p := newFakeNativeAudio()
		players = append(players, p)
		return p, nil
	}

	ent, ok := app.statEntryForPreview(provider.LocalHostID, audioPath)
	if !ok {
		t.Fatal("failed to stat song.mp3")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil || pt.Plan.Kind != preview.KindNativeAudio || pt.Plan.PluginID != "native.audio" {
		t.Fatalf("unexpected audio preview plan: %+v", pt)
	}
	if pt.needsWebView() {
		t.Fatal("native audio preview must not require a WebView")
	}
	vs := pt.nativeAudio
	if vs == nil || len(players) != 1 {
		t.Fatalf("expected native audio state/opener, vs=%v players=%d", vs, len(players))
	}
	p := players[0]
	if p.playing || p.plays != 0 {
		t.Fatalf("new audio should stay paused: playing=%v plays=%d", p.playing, p.plays)
	}
	if p.rate != 1 || p.volume != 1 || p.preservedPitch {
		t.Fatalf("default prefs = rate %v vol %v pitch=%v", p.rate, p.volume, p.preservedPitch)
	}

	focusedSeen := false
	tt := ui.NewTester(func(c *ui.Context) {
		app.View(c)
		if pt.nativeAudio != nil {
			app.focusNativeAudio(pt.nativeAudio)
			if pt.nativeAudio.focusRegion.Focused(c) {
				focusedSeen = true
			}
		}
	}, 1500, 820)
	tt.Frame()
	if !tt.HasText("0:00 / 2:00") {
		t.Fatalf("expected native audio time label, texts=%v", tt.Texts())
	}
	if !focusedSeen {
		t.Fatal("audio focus handle was never reported focused")
	}
	if err := tt.Click(app.t("preview.audio_seek")); err != nil {
		t.Fatalf("click seek bar failed: %v", err)
	}
	tt.Frame()
	seekTarget := p.lastSeek
	if d := seekTarget - time.Minute; d < -100*time.Millisecond || d > 100*time.Millisecond {
		t.Fatalf("seek click target = %v, want about 1m", seekTarget)
	}

	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !p.playing {
		t.Fatal("Space on focused audio player should start playback")
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if d := p.lastSeek - (seekTarget + 10*time.Second); d < -10*time.Millisecond || d > 10*time.Millisecond {
		t.Fatalf("Right arrow seek = %v, want %v", p.lastSeek, seekTarget+10*time.Second)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if d := p.lastSeek - seekTarget; d < -10*time.Millisecond || d > 10*time.Millisecond {
		t.Fatalf("Left arrow seek = %v, want %v", p.lastSeek, seekTarget)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if got := app.nativeAudioVolumeValue(); got < 0.89 || got > 0.91 {
		t.Fatalf("volume after ArrowDown = %v, want 0.9", got)
	}
	if got := p.volume; got < 0.89 || got > 0.91 {
		t.Fatalf("player volume after ArrowDown = %v, want 0.9", got)
	}
	tt.Key(0, ui.KeyM)
	tt.Frame()
	if !app.audioMuted || p.volume != 0 {
		t.Fatalf("M should mute: muted=%v playerVol=%v", app.audioMuted, p.volume)
	}
	tt.Key(0, ui.KeyM)
	tt.Frame()
	if app.audioMuted || p.volume < 0.89 || p.volume > 0.91 {
		t.Fatalf("second M should restore volume 0.9: muted=%v playerVol=%v", app.audioMuted, p.volume)
	}
	if err := tt.Click(app.t("preview.audio_volume")); err != nil {
		t.Fatalf("click volume slider failed: %v", err)
	}
	tt.Frame()
	if got := app.nativeAudioVolumeValue(); got < 0.45 || got > 0.55 {
		t.Fatalf("volume after slider click = %v, want about 0.5", got)
	}
	if !app.nativeAudioInput(pt, vs, ui.InputEvent{Kind: ui.InputKeyDown, Code: ui.CodeDigit5}) {
		t.Fatal("digit shortcut should be handled by audio player")
	}
	if p.rate != 1.5 || app.audioRate != 1.5 || !p.preservedPitch {
		t.Fatalf("rate after digit 5 = %v (app %v) pitch=%v, want 1.5 preserving pitch", p.rate, app.audioRate, p.preservedPitch)
	}

	// Pause and replay from the start once ended.
	app.toggleNativeAudioPlay(pt, vs)
	if p.playing {
		t.Fatal("toggle should pause playing audio")
	}
	p.ended = true
	p.position = p.duration
	p.playing = false
	app.toggleNativeAudioPlay(pt, vs)
	if !p.playing || p.ended || p.lastSeek != 0 {
		t.Fatalf("ended audio should replay from start: playing=%v ended=%v seek=%v", p.playing, p.ended, p.lastSeek)
	}

	// Inspector keeps the player alive and playing.
	pt.ShowInspector = true
	tt.Frame()
	if pt.nativeAudio != vs || p.closed || !p.playing {
		t.Fatalf("inspector should keep audio state/playback: state=%v closed=%v playing=%v", pt.nativeAudio == vs, p.closed, p.playing)
	}
	pt.ShowInspector = false
	tt.Frame()
	if pt.nativeAudio != vs {
		t.Fatal("returning from inspector should keep the same audio state")
	}

	// Session preferences carry to the next audio preview; replacing the
	// preview tab releases the previous player.
	secondPath := filepath.Join(tmp, "second.mp3")
	if err := os.WriteFile(secondPath, []byte("ID3second"), 0o644); err != nil {
		t.Fatal(err)
	}
	ent2, _ := app.statEntryForPreview(provider.LocalHostID, secondPath)
	app.openFileInNewPreviewTab(ent2)
	if len(players) != 2 {
		t.Fatalf("expected second audio opener, players=%d", len(players))
	}
	p2 := players[1]
	if p2.rate != 1.5 || p2.volume < 0.45 || p2.volume > 0.55 || !p2.preservedPitch {
		t.Fatalf("second audio prefs = rate %v vol %v pitch=%v, want 1.5 / ~0.5 / true", p2.rate, p2.volume, p2.preservedPitch)
	}
	pt.destroyNativeAudio()
	if !p.closed {
		t.Fatal("destroying the audio preview should close its player")
	}
	app.destroyAllPreviewWebViews()
	if !p2.closed {
		t.Fatal("destroying previews should close the audio player")
	}
}

func TestNativeAudioExclusivePlayback(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	paths := []string{filepath.Join(tmp, "one.mp3"), filepath.Join(tmp, "two.mp3")}
	for _, path := range paths {
		if err := os.WriteFile(path, []byte("ID3"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var players []*fakeNativeAudioPlayer
	app.audioOpenFn = func(ent provider.Entry) (nativeAudioPlayer, error) {
		p := newFakeNativeAudio()
		players = append(players, p)
		return p, nil
	}

	ent1, _ := app.statEntryForPreview(provider.LocalHostID, paths[0])
	app.openFileInNewPreviewTab(ent1)
	pt1 := app.activePreviewTab()
	pt1.Pinned = true
	ent2, _ := app.statEntryForPreview(provider.LocalHostID, paths[1])
	app.openFileInNewPreviewTab(ent2)
	pt2 := app.activePreviewTab()
	if pt1 == pt2 || len(players) != 2 {
		t.Fatalf("expected two pinned/hidden audio preview states, same=%v players=%d", pt1 == pt2, len(players))
	}
	p1, p2 := players[0], players[1]
	app.toggleNativeAudioPlay(pt1, pt1.nativeAudio)
	if !p1.playing {
		t.Fatal("first audio should play")
	}
	app.toggleNativeAudioPlay(pt2, pt2.nativeAudio)
	if !p2.playing || p1.playing {
		t.Fatalf("playing second audio must pause first: p1=%v p2=%v", p1.playing, p2.playing)
	}
	app.toggleNativeAudioPlay(pt1, pt1.nativeAudio)
	if !p1.playing || p2.playing {
		t.Fatalf("playing first audio must pause second: p1=%v p2=%v", p1.playing, p2.playing)
	}
}

func TestNativeAudioErrorRetryAndDecodeFailure(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	audioPath := filepath.Join(tmp, "broken.flac")
	if err := os.WriteFile(audioPath, []byte("not-audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	openErr := errors.New("audio: unknown format")
	calls := 0
	var player *fakeNativeAudioPlayer
	app.audioOpenFn = func(ent provider.Entry) (nativeAudioPlayer, error) {
		calls++
		if calls == 1 {
			return nil, openErr
		}
		player = newFakeNativeAudio()
		return player, nil
	}
	ent, _ := app.statEntryForPreview(provider.LocalHostID, audioPath)
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	vs := pt.nativeAudio
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	if vs == nil || vs.phase != naPhaseError || !tt.HasText(app.t("preview.audio_failed_title")) {
		t.Fatalf("expected audio error card, state=%+v texts=%v", vs, tt.Texts())
	}
	if _, found := tt.Find(app.t("preview.audio_retry")); !found {
		t.Fatalf("expected retry button on audio error card, texts=%v", tt.Texts())
	}
	if err := tt.Click(app.t("preview.audio_retry")); err != nil {
		t.Fatalf("click retry failed: %v", err)
	}
	tt.Frame()
	vs = pt.nativeAudio
	if vs == nil || vs.phase != naPhaseReady || player == nil || vs.player == nil {
		t.Fatalf("retry should open a fresh player, state=%+v player=%v", vs, player != nil)
	}
	// A decoder/source failure while ready transitions back to the error card.
	player.err = errors.New("audio: corrupt frame")
	tt.Frame()
	if vs.phase != naPhaseError || !player.closed || !tt.HasText(app.t("preview.audio_failed_title")) {
		t.Fatalf("decode failure should show error card and close player: phase=%v closed=%v", vs.phase, player.closed)
	}
}

func writeTestWAV(t *testing.T, path string) {
	t.Helper()
	sound := mygoaudio.NewSound(8000, 1, make([]float32, 8000))
	var buf bytes.Buffer
	if err := sound.WriteWAV(&buf); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAudioRealWAVLocalAndRemote(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	localPath := filepath.Join(tmp, "tone.wav")
	writeTestWAV(t, localPath)
	ent, ok := app.statEntryForPreview(provider.LocalHostID, localPath)
	if !ok {
		t.Fatal("failed to stat tone.wav")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil || pt.Plan.Kind != preview.KindNativeAudio || pt.nativeAudio == nil || pt.nativeAudio.phase != naPhaseReady {
		t.Fatalf("expected ready native audio state for WAV, got %+v", pt)
	}
	if pt.needsWebView() || pt.nativeAudio.player == nil {
		t.Fatal("WAV preview should open a native player without a WebView")
	}
	if dur := pt.nativeAudio.player.Duration(); dur < 900*time.Millisecond || dur > 1100*time.Millisecond {
		t.Fatalf("WAV duration = %v, want about 1s", dur)
	}
	pt.destroyNativeAudio()

	// Remote host: the same WAV streams through the provider block reader.
	remoteID := provider.HostID("daemon:audio-test")
	localProv, _ := app.eng.Registry.Get(provider.LocalHostID)
	app.eng.Registry.Register(hostOverrideProvider{FileProvider: localProv, host: remoteID})
	remoteEnt := provider.Entry{
		HostID: remoteID, Path: localPath, Name: "tone.wav", Ext: ".wav",
		MimeType: "audio/wav", Size: ent.Size,
	}
	pt2 := &PreviewTab{ID: 9100, HostID: remoteID, Path: localPath, LoadGen: 1, Plan: preview.Plan{Kind: preview.KindNativeAudio, PluginID: "native.audio", Entry: remoteEnt}}
	app.startNativeAudioLoad(pt2, remoteEnt, 1)
	defer pt2.destroyNativeAudio()
	if pt2.nativeAudio == nil || pt2.nativeAudio.phase != naPhaseReady || pt2.nativeAudio.player == nil {
		t.Fatalf("remote WAV should decode through the block reader, state=%+v", pt2.nativeAudio)
	}
	if dur := pt2.nativeAudio.player.Duration(); dur < 900*time.Millisecond || dur > 1100*time.Millisecond {
		t.Fatalf("remote WAV duration = %v, want about 1s", dur)
	}
}
