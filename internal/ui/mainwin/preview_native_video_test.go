package mainwin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

type fakeNativeVideoPlayer struct {
	source    string
	ready     bool
	buffering bool
	playing   bool
	ended     bool
	err       error
	duration  time.Duration
	position  time.Duration
	lastSeek  time.Duration
	rate      float64
	volume    float64
	muted     bool
	closed    bool
	plays     int
	pauses    int
	events    []string
}

func newFakeNativeVideo(source string) *fakeNativeVideoPlayer {
	return &fakeNativeVideoPlayer{
		source:   source,
		ready:    true,
		duration: 2 * time.Minute,
		rate:     1,
		volume:   1,
	}
}

func (f *fakeNativeVideoPlayer) Raw() *ui.VideoPlayer { return nil }
func (f *fakeNativeVideoPlayer) Ready() bool          { return f.ready }
func (f *fakeNativeVideoPlayer) Buffering() bool      { return f.buffering }
func (f *fakeNativeVideoPlayer) Playing() bool        { return f.playing }
func (f *fakeNativeVideoPlayer) Ended() bool          { return f.ended }
func (f *fakeNativeVideoPlayer) Err() error           { return f.err }
func (f *fakeNativeVideoPlayer) Size() (int, int)     { return 1280, 720 }
func (f *fakeNativeVideoPlayer) Duration() time.Duration {
	return f.duration
}
func (f *fakeNativeVideoPlayer) Position() time.Duration { return f.position }
func (f *fakeNativeVideoPlayer) Play() {
	f.playing = true
	f.ended = false
	f.plays++
	f.events = append(f.events, "play")
}
func (f *fakeNativeVideoPlayer) Pause() {
	f.playing = false
	f.pauses++
	f.events = append(f.events, "pause")
}
func (f *fakeNativeVideoPlayer) Seek(d time.Duration) {
	f.position = d
	f.lastSeek = d
	f.events = append(f.events, "seek")
}
func (f *fakeNativeVideoPlayer) SetRate(r float64)   { f.rate = r }
func (f *fakeNativeVideoPlayer) SetVolume(v float64) { f.volume = v }
func (f *fakeNativeVideoPlayer) SetMuted(m bool)     { f.muted = m }
func (f *fakeNativeVideoPlayer) Close() {
	f.closed = true
	f.playing = false
}

type hostOverrideProvider struct {
	provider.FileProvider
	host provider.HostID
}

func (p hostOverrideProvider) HostID() provider.HostID { return p.host }
func (p hostOverrideProvider) DisplayName() string     { return string(p.host) }
func (p hostOverrideProvider) Kind() string            { return "daemon" }

func TestNativeVideoLocalPreviewControlsFullscreenAndLifecycle(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	videoPath := filepath.Join(tmp, "clip.mp4")
	if err := os.WriteFile(videoPath, []byte("fake-mp4-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	var openedPaths []string
	var players []*fakeNativeVideoPlayer
	app.videoOpenPathFn = func(path string) (nativeVideoPlayer, error) {
		openedPaths = append(openedPaths, path)
		p := newFakeNativeVideo(path)
		players = append(players, p)
		return p, nil
	}

	ent, ok := app.statEntryForPreview(provider.LocalHostID, videoPath)
	if !ok {
		t.Fatal("failed to stat clip.mp4")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil || pt.Plan.Kind != preview.KindNativeVideo || pt.Plan.PluginID != "native.video" {
		t.Fatalf("unexpected video preview plan: %+v", pt)
	}
	if pt.needsWebView() {
		t.Fatal("native video preview must not require a WebView")
	}
	vs := pt.nativeVideo
	if vs == nil || len(players) != 1 {
		t.Fatalf("expected native video state/opener, vs=%v players=%d", vs, len(players))
	}
	p := players[0]
	if p.source != videoPath || len(openedPaths) != 1 {
		t.Fatalf("opened %v, want local path %q", openedPaths, videoPath)
	}
	if p.playing || p.plays != 0 || p.pauses == 0 {
		t.Fatalf("new video should stay paused on its first frame: playing=%v plays=%d pauses=%d", p.playing, p.plays, p.pauses)
	}
	if p.rate != 1 || p.volume != 1 || p.muted {
		t.Fatalf("default prefs = rate %v vol %v muted %v", p.rate, p.volume, p.muted)
	}

	focusedSeen := false
	tt := ui.NewTester(func(c *ui.Context) {
		app.View(c)
		if pt.nativeVideo != nil {
			app.focusNativeVideo(pt.nativeVideo, pt.nativeVideo.fullscreen)
			if pt.nativeVideo.focusRegion.Focused(c) {
				focusedSeen = true
			}
		}
	}, 1500, 820)
	tt.Frame()
	if !tt.HasText("0:00 / 2:00") {
		t.Fatalf("expected native player time label, texts=%v", tt.Texts())
	}
	// Quick click on the middle of the seek bar seeks to 50%.
	if err := tt.Click(app.t("preview.video_seek")); err != nil {
		t.Fatalf("click seek bar failed: %v", err)
	}
	tt.Frame()
	if p.lastSeek != time.Minute {
		t.Fatalf("seek click target = %v, want 1m", p.lastSeek)
	}
	tt.Frame()
	if !focusedSeen {
		t.Fatal("player handle was never reported focused")
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !p.playing {
		t.Fatal("Space on focused player should start playback")
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if p.lastSeek != time.Minute+10*time.Second {
		t.Fatalf("Right arrow seek = %v, want 1m10s", p.lastSeek)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if p.lastSeek != time.Minute {
		t.Fatalf("Left arrow seek = %v, want 1m", p.lastSeek)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if got := app.nativeVideoVolumeValue(); got < 0.89 || got > 0.91 {
		t.Fatalf("volume after ArrowDown = %v, want 0.9", got)
	}
	tt.Key(0, ui.KeyM)
	tt.Frame()
	if !p.muted || !app.videoMuted {
		t.Fatal("M on focused player should mute")
	}
	tt.Key(0, ui.KeyM)
	tt.Frame()
	if p.muted || app.videoMuted {
		t.Fatal("second M should unmute")
	}
	if err := tt.Click(app.t("preview.video_volume")); err != nil {
		t.Fatalf("click volume slider failed: %v", err)
	}
	tt.Frame()
	if got := app.nativeVideoVolumeValue(); got < 0.49 || got > 0.51 {
		t.Fatalf("volume after slider click = %v, want 0.5", got)
	}
	if !app.nativeVideoInput(pt, vs, ui.InputEvent{Kind: ui.InputKeyDown, Code: ui.CodeDigit5}, false) {
		t.Fatal("digit shortcut should be handled by player")
	}
	if p.rate != 1.5 || app.videoRate != 1.5 {
		t.Fatalf("rate after digit 5 = %v (app %v), want 1.5", p.rate, app.videoRate)
	}

	// Fullscreen overlay + Escape.
	tt.Key(0, ui.KeyF)
	tt.Frame()
	if !vs.fullscreen || app.videoFullscreen != pt {
		t.Fatalf("expected fullscreen overlay, fullscreen=%v owner=%p", vs.fullscreen, app.videoFullscreen)
	}
	tt.Frame()
	if _, found := tt.Find(app.t("preview.video_exit_fullscreen")); !found {
		t.Fatalf("expected exit-fullscreen control in overlay, texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if vs.fullscreen || app.videoFullscreen != nil {
		t.Fatalf("Escape should exit fullscreen: fullscreen=%v owner=%v", vs.fullscreen, app.videoFullscreen)
	}

	// Pause / replay.
	app.toggleNativeVideoPlay(pt, vs)
	if p.playing {
		t.Fatal("toggle should pause a playing video")
	}
	p.ended = true
	p.position = p.duration
	p.playing = false
	app.toggleNativeVideoPlay(pt, vs)
	if !p.playing || p.ended || p.lastSeek != 0 {
		t.Fatalf("ended video should replay from start: playing=%v ended=%v seek=%v", p.playing, p.ended, p.lastSeek)
	}

	// Preferences are shared across videos in this process.
	secondPath := filepath.Join(tmp, "second.mp4")
	if err := os.WriteFile(secondPath, []byte("second"), 0o644); err != nil {
		t.Fatal(err)
	}
	ent2, _ := app.statEntryForPreview(provider.LocalHostID, secondPath)
	app.openFileInNewPreviewTab(ent2)
	if len(players) != 2 {
		t.Fatalf("expected second video opener, players=%d", len(players))
	}
	p2 := players[1]
	if p2.rate != 1.5 || p2.volume < 0.49 || p2.volume > 0.51 {
		t.Fatalf("second video prefs = rate %v vol %v, want 1.5 / 0.5", p2.rate, p2.volume)
	}

	// Hiding the preview releases the video; showing it again opens a fresh one.
	pt2 := app.activePreviewTab()
	pt2.ShowInspector = true
	tt.Frame()
	if !p2.closed || pt2.nativeVideo != nil {
		t.Fatalf("hiding preview should close player: closed=%v state=%v", p2.closed, pt2.nativeVideo != nil)
	}
	pt2.ShowInspector = false
	tt.Frame()
	if len(players) != 3 || pt2.nativeVideo == nil {
		t.Fatalf("showing preview again should open a new player, players=%d state=%v", len(players), pt2.nativeVideo)
	}
}

func TestNativeVideoRemoteStreamFallbackResumesAndCleansUp(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	remoteID := provider.HostID("daemon:video-test")
	localProv, _ := app.eng.Registry.Get(provider.LocalHostID)
	app.eng.Registry.Register(hostOverrideProvider{FileProvider: localProv, host: remoteID})

	remotePath := filepath.Join(tmp, "remote.mp4")
	payload := []byte("REMOTE-VIDEO-PAYLOAD")
	if err := os.WriteFile(remotePath, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	ent := provider.Entry{
		HostID: remoteID, Path: remotePath, Name: "remote.mp4", Ext: ".mp4",
		MimeType: "video/mp4", Size: int64(len(payload)),
	}
	const streamURL = "http://127.0.0.1:9/api/file/stream?nonce=test&file=tok"
	pt := &PreviewTab{
		ID: 9001, HostID: remoteID, Path: remotePath,
		Plan: preview.Plan{Kind: preview.KindNativeVideo, PluginID: "native.video", Token: "tok", StreamURL: streamURL, Entry: ent},
	}
	defer pt.destroyNativeVideo()

	var urlOpened, pathOpened string
	var urlPlayers, pathPlayers []*fakeNativeVideoPlayer
	app.videoOpenURLFn = func(raw string) (nativeVideoPlayer, error) {
		urlOpened = raw
		p := newFakeNativeVideo(raw)
		urlPlayers = append(urlPlayers, p)
		return p, nil
	}
	app.videoOpenPathFn = func(path string) (nativeVideoPlayer, error) {
		pathOpened = path
		p := newFakeNativeVideo(path)
		pathPlayers = append(pathPlayers, p)
		return p, nil
	}

	app.startNativeVideo(pt, ent, 1)
	vs := pt.nativeVideo
	if vs == nil || len(urlPlayers) != 1 || urlOpened != streamURL {
		t.Fatalf("remote video should open stream URL %q, opened %q players=%d", streamURL, urlOpened, len(urlPlayers))
	}
	if pathOpened != "" {
		t.Fatalf("remote stream should not open a local path initially: %q", pathOpened)
	}

	streamPlayer := urlPlayers[0]
	streamPlayer.position = 42 * time.Second
	streamPlayer.playing = true
	vs.playingWanted = true
	app.pollNativeVideo(pt, vs)
	if vs.lastPos != 42*time.Second {
		t.Fatalf("lastPos = %v, want 42s", vs.lastPos)
	}

	// Transport error triggers automatic fallback download (small file).
	streamPlayer.err = errors.New("connection reset by peer")
	app.pollNativeVideo(pt, vs)
	if !streamPlayer.closed {
		t.Fatal("failed stream player should be closed")
	}
	if !vs.usingFallback || vs.tempPath == "" || len(pathPlayers) != 1 {
		t.Fatalf("fallback did not open: using=%v temp=%q players=%d", vs.usingFallback, vs.tempPath, len(pathPlayers))
	}
	if !strings.HasPrefix(filepath.Base(vs.tempPath), "sonar-video-") {
		t.Fatalf("unexpected temp path %q", vs.tempPath)
	}
	got, err := os.ReadFile(vs.tempPath)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("downloaded temp file = %q err=%v, want %q", got, err, payload)
	}
	fallbackPlayer := pathPlayers[0]
	if pathOpened != vs.tempPath || fallbackPlayer.source != vs.tempPath {
		t.Fatalf("fallback opened %q, want temp %q", pathOpened, vs.tempPath)
	}
	app.pollNativeVideo(pt, vs)
	if fallbackPlayer.lastSeek != 42*time.Second || !fallbackPlayer.playing {
		t.Fatalf("fallback should resume at 42s playing: seek=%v playing=%v events=%v", fallbackPlayer.lastSeek, fallbackPlayer.playing, fallbackPlayer.events)
	}
	tempPath := vs.tempPath
	pt.destroyNativeVideo()
	if !fallbackPlayer.closed {
		t.Fatal("closing preview should release fallback player")
	}
	if _, err := os.Stat(tempPath); !os.IsNotExist(err) {
		t.Fatalf("closing preview should delete temp file %q, stat err=%v", tempPath, err)
	}
}

func TestNativeVideoLargeRemoteConfirmAndUnsupportedError(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	// Unsupported format on a local file shows the native error state with an
	// external-open action and never falls back to downloading.
	localPath := filepath.Join(tmp, "bad.mp4")
	if err := os.WriteFile(localPath, []byte("bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	badFake := newFakeNativeVideo(localPath)
	badFake.err = errors.New("no decoder available for codec")
	app.videoOpenPathFn = func(path string) (nativeVideoPlayer, error) { return badFake, nil }
	ent, _ := app.statEntryForPreview(provider.LocalHostID, localPath)
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	vs := pt.nativeVideo
	if vs == nil || vs.phase != nvPhaseError || !vs.errUnsupported {
		t.Fatalf("unsupported video state = %+v", vs)
	}
	if !tt.HasText(app.t("preview.video_unsupported_title")) {
		t.Fatalf("expected unsupported error title, texts=%v", tt.Texts())
	}
	if !tt.HasText(app.t("preview.open_default_app")) {
		t.Fatalf("local error should offer external open, texts=%v", tt.Texts())
	}

	// A remote video over the 512 MiB threshold asks before downloading; Tab +
	// Enter confirms and opens the downloaded temp file.
	remoteID := provider.HostID("daemon:video-large")
	localProv, _ := app.eng.Registry.Get(provider.LocalHostID)
	app.eng.Registry.Register(hostOverrideProvider{FileProvider: localProv, host: remoteID})
	remotePath := filepath.Join(tmp, "huge.mp4")
	if err := os.WriteFile(remotePath, []byte("huge-video"), 0o644); err != nil {
		t.Fatal(err)
	}
	largeEnt := provider.Entry{
		HostID: remoteID, Path: remotePath, Name: "huge.mp4", Ext: ".mp4",
		MimeType: "video/mp4", Size: nativeVideoAutoDownloadLimit + 1,
	}
	largePt := &PreviewTab{
		ID: 9002, HostID: remoteID, Path: remotePath,
		Plan: preview.Plan{Kind: preview.KindNativeVideo, PluginID: "native.video", StreamURL: "http://127.0.0.1:9/large", Entry: largeEnt},
	}
	defer largePt.destroyNativeVideo()
	var streamPlayer *fakeNativeVideoPlayer
	var fallbackPlayer *fakeNativeVideoPlayer
	app.videoOpenURLFn = func(raw string) (nativeVideoPlayer, error) {
		streamPlayer = newFakeNativeVideo(raw)
		return streamPlayer, nil
	}
	app.videoOpenPathFn = func(path string) (nativeVideoPlayer, error) {
		fallbackPlayer = newFakeNativeVideo(path)
		return fallbackPlayer, nil
	}
	app.startNativeVideo(largePt, largeEnt, 1)
	streamPlayer.err = errors.New("stream timed out")
	app.pollNativeVideo(largePt, largePt.nativeVideo)
	if largePt.nativeVideo.phase != nvPhaseConfirming {
		t.Fatalf("large video phase = %v, want confirming", largePt.nativeVideo.phase)
	}
	if !app.hasConfirmRequests() {
		t.Fatal("expected download confirmation for large remote video")
	}
	tt.Frame()
	if !tt.HasText(app.t("preview.video_download_title")) {
		t.Fatalf("expected download confirmation dialog, texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if largePt.nativeVideo.phase != nvPhaseLoading || fallbackPlayer == nil || !largePt.nativeVideo.usingFallback {
		t.Fatalf("confirmed download should open fallback: phase=%v fallback=%v using=%v", largePt.nativeVideo.phase, fallbackPlayer != nil, largePt.nativeVideo.usingFallback)
	}
}

var _ = time.Second
