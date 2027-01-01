package mainwin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
	mygovideo "github.com/egoist/mygo/ui/video"
)

const (
	nativeVideoAutoDownloadLimit int64 = 512 * 1024 * 1024
	nativeVideoControlsHideDelay       = 2500 * time.Millisecond
)

var nativeVideoRates = []float64{0.5, 0.75, 1, 1.25, 1.5, 2}

// nativeVideoPlayer is the slice of *ui.VideoPlayer the preview manages. It is
// an interface so tests can drive the state machine with a fake engine.
type nativeVideoPlayer interface {
	Raw() *ui.VideoPlayer
	Ready() bool
	Buffering() bool
	Playing() bool
	Ended() bool
	Err() error
	Size() (int, int)
	Duration() time.Duration
	Position() time.Duration
	Play()
	Pause()
	Seek(time.Duration)
	SetRate(float64)
	SetVolume(float64)
	SetMuted(bool)
	Close()
}

type mygoNativeVideoPlayer struct {
	p *ui.VideoPlayer
}

func (m *mygoNativeVideoPlayer) Raw() *ui.VideoPlayer    { return m.p }
func (m *mygoNativeVideoPlayer) Ready() bool             { return m.p.Ready() }
func (m *mygoNativeVideoPlayer) Buffering() bool         { return m.p.Buffering() }
func (m *mygoNativeVideoPlayer) Playing() bool           { return m.p.Playing() }
func (m *mygoNativeVideoPlayer) Ended() bool             { return m.p.Ended() }
func (m *mygoNativeVideoPlayer) Err() error              { return m.p.Err() }
func (m *mygoNativeVideoPlayer) Size() (int, int)        { return m.p.Size() }
func (m *mygoNativeVideoPlayer) Duration() time.Duration { return m.p.Duration() }
func (m *mygoNativeVideoPlayer) Position() time.Duration { return m.p.Position() }
func (m *mygoNativeVideoPlayer) Play()                   { m.p.Play() }
func (m *mygoNativeVideoPlayer) Pause()                  { m.p.Pause() }
func (m *mygoNativeVideoPlayer) Seek(d time.Duration)    { m.p.Seek(d) }
func (m *mygoNativeVideoPlayer) SetRate(r float64)       { m.p.SetRate(r) }
func (m *mygoNativeVideoPlayer) SetVolume(v float64)     { m.p.SetVolume(v) }
func (m *mygoNativeVideoPlayer) SetMuted(muted bool)     { m.p.SetMuted(muted) }
func (m *mygoNativeVideoPlayer) Close()                  { m.p.Close() }

type nativeVideoPhase uint8

const (
	nvPhaseLoading nativeVideoPhase = iota
	nvPhaseError
	nvPhaseDownloading
	nvPhaseConfirming
)

type nativeVideoDownload struct {
	cancel context.CancelFunc
	path   string
	part   string
	bytes  atomic.Int64
	total  atomic.Int64
}

// nativeVideoState backs one native video preview tab. Playback methods are
// called on the UI thread only; download progress bytes/total are atomics read
// by the view.
type nativeVideoState struct {
	app       *App
	hostID    provider.HostID
	path      string
	entry     provider.Entry
	streamURL string
	gen       uint64

	player nativeVideoPlayer
	phase  nativeVideoPhase

	usingFallback bool
	tempPath      string
	download      *nativeVideoDownload

	resumePos     time.Duration
	resumePlay    bool
	lastPos       time.Duration
	pendingSeek   time.Duration
	pendingPlay   bool
	playingWanted bool

	errMsg         string
	errUnsupported bool
	errFramework   bool

	focusRegion            ui.Handle
	fullscreenFocus        ui.Handle
	fullscreenFocusPending bool
	fullscreen             bool

	controlsUntil  time.Time
	lastPX, lastPY float32
	stageWidth     float32
	seekWidth      float32
	scrubbing      bool
	scrubRatio     float32
	volumeDrag     bool
}

func (a *App) openNativeVideoPath(path string) (nativeVideoPlayer, error) {
	if a.videoOpenPathFn != nil {
		return a.videoOpenPathFn(path)
	}
	p, err := mygovideo.Open(path)
	if err != nil {
		return nil, err
	}
	return &mygoNativeVideoPlayer{p: p}, nil
}

func (a *App) openNativeVideoURL(rawURL string) (nativeVideoPlayer, error) {
	if a.videoOpenURLFn != nil {
		return a.videoOpenURLFn(rawURL)
	}
	p, err := mygovideo.OpenURL(rawURL)
	if err != nil {
		return nil, err
	}
	return &mygoNativeVideoPlayer{p: p}, nil
}

func (a *App) nativeVideoOpenerAvailable() bool {
	return a.win != nil || a.videoOpenPathFn != nil || a.videoOpenURLFn != nil
}

func (a *App) nativeVideoRateValue() float64 {
	if a.videoRate > 0 {
		return a.videoRate
	}
	return 1
}

func (a *App) nativeVideoVolumeValue() float64 {
	if a.videoVolumeSet {
		return clampFloat32(a.videoVolume, 0, 1)
	}
	return 1
}

func (a *App) nativeVideoMutedValue() bool {
	return a.videoMuted
}

func (a *App) applyNativeVideoPrefs(p nativeVideoPlayer) {
	if p == nil {
		return
	}
	p.SetRate(a.nativeVideoRateValue())
	p.SetVolume(a.nativeVideoVolumeValue())
	p.SetMuted(a.nativeVideoMutedValue())
}

func clampFloat32(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (a *App) startNativeVideoIfAvailable(pt *PreviewTab, ent provider.Entry, gen uint64) {
	if pt == nil || pt.Plan.Kind != preview.KindNativeVideo || !a.nativeVideoOpenerAvailable() {
		return
	}
	a.startNativeVideo(pt, ent, gen)
}

func (a *App) ensureNativeVideoForView(pt *PreviewTab) {
	if pt == nil || pt.Plan.Kind != preview.KindNativeVideo {
		return
	}
	if pt.nativeVideo != nil {
		return
	}
	a.startNativeVideoIfAvailable(pt, pt.Plan.Entry, pt.LoadGen)
}

func (a *App) startNativeVideo(pt *PreviewTab, ent provider.Entry, gen uint64) {
	if pt == nil {
		return
	}
	pt.destroyNativeVideo()
	vs := &nativeVideoState{
		app:       a,
		hostID:    ent.HostID,
		path:      pt.Path,
		entry:     ent,
		streamURL: pt.Plan.StreamURL,
		gen:       gen,
		phase:     nvPhaseLoading,
	}
	if vs.streamURL == "" && pt.Plan.Token != "" && a.eng != nil && a.eng.Preview != nil {
		vs.streamURL = a.eng.Preview.StreamURL(pt.Plan.Token)
	}
	pt.nativeVideo = vs
	a.openNativeVideoCurrentSource(pt, vs)
}

func (a *App) openNativeVideoCurrentSource(pt *PreviewTab, vs *nativeVideoState) {
	var (
		p   nativeVideoPlayer
		err error
	)
	switch {
	case vs.usingFallback && vs.tempPath != "":
		p, err = a.openNativeVideoPath(vs.tempPath)
	case vs.hostID == provider.LocalHostID:
		p, err = a.openNativeVideoPath(vs.path)
	default:
		if strings.TrimSpace(vs.streamURL) == "" {
			err = errors.New("stream URL unavailable")
		} else {
			p, err = a.openNativeVideoURL(vs.streamURL)
		}
	}
	if err != nil {
		a.handleNativeVideoError(pt, vs, err)
		return
	}
	vs.player = p
	vs.phase = nvPhaseLoading
	vs.errMsg = ""
	vs.errUnsupported = false
	vs.errFramework = false
	// New videos start paused on their first frame until the user presses play.
	p.Pause()
	a.applyNativeVideoPrefs(p)
	if a.win != nil {
		a.win.Invalidate()
	}
}

// pollNativeVideo advances readiness, pending seeks/autoplay, and error states.
func (a *App) pollNativeVideo(pt *PreviewTab, vs *nativeVideoState) {
	if pt == nil || vs == nil || pt.nativeVideo != vs {
		return
	}
	if vs.phase != nvPhaseLoading || vs.player == nil {
		return
	}
	p := vs.player
	if err := p.Err(); err != nil {
		a.handleNativeVideoError(pt, vs, err)
		return
	}
	if p.Ready() {
		if vs.pendingSeek > 0 {
			target := vs.pendingSeek
			vs.pendingSeek = 0
			vs.lastPos = target
			p.Seek(target)
		}
		if vs.pendingPlay {
			vs.pendingPlay = false
			vs.playingWanted = true
			p.Play()
			a.pokeNativeVideoControls(vs, time.Now())
		}
		if pos := p.Position(); pos > 0 {
			vs.lastPos = pos
		}
	}
	if p.Ended() {
		vs.playingWanted = false
		vs.pendingPlay = false
	}
}

func isUnsupportedNativeVideoError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, mygovideo.ErrUnsupported) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, marker := range []string{
		"unsupported", "not supported", "no decoder", "decoder", "codec",
		"cannot decode", "can't decode", "invalid data", "media type",
		"fourcc", "gstreamer", "no plugin", "missing plugin", "unsupported format",
		"format is not", "cannot play", "can't play",
		"could not play the video (error 3", "could not play the video (error 4",
		"could not play the video (error 5",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

func (a *App) handleNativeVideoError(pt *PreviewTab, vs *nativeVideoState, err error) {
	if pt == nil || vs == nil || pt.nativeVideo != vs {
		return
	}
	if err == nil {
		err = errors.New("playback failed")
	}
	if vs.player != nil {
		wasPlaying := vs.playingWanted || vs.player.Playing()
		if !vs.player.Ended() {
			if pos := vs.player.Position(); pos > 0 {
				vs.lastPos = pos
			}
		}
		vs.resumePos = vs.lastPos
		vs.resumePlay = wasPlaying
		vs.player.Close()
		vs.player = nil
	}
	unsupported := errors.Is(err, mygovideo.ErrUnsupported) || isUnsupportedNativeVideoError(err)
	framework := errors.Is(err, mygovideo.ErrUnsupported)
	vs.errMsg = err.Error()
	vs.errUnsupported = unsupported
	vs.errFramework = framework
	vs.pendingSeek = 0
	vs.pendingPlay = false
	vs.playingWanted = false

	// Remote streams fall back to a local temporary download for transport
	// failures, never for codec/format errors. A fallback file that fails again
	// stays in the error state.
	if vs.hostID != provider.LocalHostID && !vs.usingFallback && !unsupported {
		if a.beginNativeVideoFallback(pt, vs) {
			return
		}
	}
	vs.phase = nvPhaseError
	if a.win != nil {
		a.win.Invalidate()
	}
}

// beginNativeVideoFallback asks for confirmation when needed, then downloads
// the remote file to a temporary file and opens it locally.
func (a *App) beginNativeVideoFallback(pt *PreviewTab, vs *nativeVideoState) bool {
	if pt == nil || vs == nil || pt.nativeVideo != vs || vs.hostID == provider.LocalHostID || vs.usingFallback || vs.download != nil {
		return false
	}
	size := vs.entry.Size
	if size > nativeVideoAutoDownloadLimit {
		vs.phase = nvPhaseConfirming
		if a.win != nil {
			a.win.Invalidate()
		}
		if vs.resumePos == 0 && vs.lastPos > 0 {
			vs.resumePos = vs.lastPos
		}
		a.confirmThen(&confirmRequest{
			title:   a.t("preview.video_download_title"),
			message: a.tf("preview.video_download_confirm", formatSize(size)),
			action:  a.t("preview.video_download_action"),
			cancel:  a.t("dialog.cancel"),
		}, func(ok bool) {
			if pt.nativeVideo != vs {
				return
			}
			if ok {
				a.startNativeVideoDownload(pt, vs)
				return
			}
			vs.phase = nvPhaseError
			vs.pendingSeek = 0
			vs.pendingPlay = false
			vs.playingWanted = false
			if a.win != nil {
				a.win.Invalidate()
			}
		})
		return true
	}
	a.startNativeVideoDownload(pt, vs)
	return true
}

func nativeVideoTempBase(entry provider.Entry) string {
	ext := strings.ToLower(filepath.Ext(entry.Name))
	if len(ext) > 10 {
		ext = ""
	}
	for _, r := range ext {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.') {
			ext = ""
			break
		}
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("sonar-video-%d%s", time.Now().UnixNano(), ext))
}

func (a *App) startNativeVideoDownload(pt *PreviewTab, vs *nativeVideoState) {
	if pt == nil || vs == nil || pt.nativeVideo != vs || vs.download != nil {
		return
	}
	if a.eng == nil || a.eng.Registry == nil {
		vs.phase = nvPhaseError
		vs.errMsg = "provider registry unavailable"
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	base := nativeVideoTempBase(vs.entry)
	job := &nativeVideoDownload{cancel: cancel, path: base, part: base + ".part"}
	if vs.entry.Size > 0 {
		job.total.Store(vs.entry.Size)
	}
	vs.download = job
	vs.phase = nvPhaseDownloading
	if vs.resumePos == 0 && vs.lastPos > 0 {
		vs.resumePos = vs.lastPos
	}
	if a.win != nil {
		a.win.Invalidate()
	}

	run := func() (string, error) {
		err := a.downloadNativeVideoFile(ctx, vs, job)
		if err != nil {
			_ = os.Remove(job.part)
			_ = os.Remove(job.path)
			cancel()
			return "", err
		}
		if err := os.Rename(job.part, job.path); err != nil {
			_ = os.Remove(job.part)
			_ = os.Remove(job.path)
			cancel()
			return "", err
		}
		cancel()
		return job.path, nil
	}

	if a.win == nil {
		path, err := run()
		a.finishNativeVideoDownload(pt, vs, job, path, err)
		return
	}
	win := a.win
	go func() {
		path, err := run()
		if win == nil {
			return
		}
		win.Update(func() {
			a.finishNativeVideoDownload(pt, vs, job, path, err)
		})
	}()
}

func (a *App) downloadNativeVideoFile(ctx context.Context, vs *nativeVideoState, job *nativeVideoDownload) error {
	p, ok := a.eng.Registry.Get(vs.hostID)
	if !ok || p == nil {
		return errors.New("provider unavailable")
	}
	rc, total, err := p.OpenRead(ctx, vs.path, provider.ReadRange{})
	if err != nil {
		return err
	}
	defer rc.Close()
	if total > 0 {
		job.total.Store(total)
	}
	f, err := os.OpenFile(job.part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	buf := make([]byte, 64*1024)
	var written int64
	for {
		if ctx.Err() != nil {
			_ = f.Close()
			return ctx.Err()
		}
		n, rerr := rc.Read(buf)
		if n > 0 {
			written += int64(n)
			if _, werr := f.Write(buf[:n]); werr != nil {
				_ = f.Close()
				return werr
			}
			job.bytes.Store(written)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = f.Close()
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	job.bytes.Store(written)
	job.total.Store(written)
	return nil
}

func (a *App) finishNativeVideoDownload(pt *PreviewTab, vs *nativeVideoState, job *nativeVideoDownload, path string, err error) {
	if pt == nil || vs == nil || pt.nativeVideo != vs || vs.download != job {
		if path != "" {
			_ = os.Remove(path)
		}
		if job != nil {
			_ = os.Remove(job.part)
			_ = os.Remove(job.path)
		}
		return
	}
	vs.download = nil
	if err != nil {
		vs.phase = nvPhaseError
		vs.errMsg = err.Error()
		vs.errUnsupported = false
		vs.errFramework = false
		vs.pendingSeek = 0
		vs.pendingPlay = false
		vs.playingWanted = false
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	if path == "" {
		path = job.path
	}
	vs.tempPath = path
	vs.usingFallback = true
	vs.phase = nvPhaseLoading
	vs.errMsg = ""
	vs.errUnsupported = false
	vs.errFramework = false
	vs.pendingSeek = vs.resumePos
	vs.pendingPlay = vs.resumePlay
	a.openNativeVideoCurrentSource(pt, vs)
}

func (a *App) cancelNativeVideoDownload(pt *PreviewTab, vs *nativeVideoState) {
	if vs == nil {
		return
	}
	job := vs.download
	vs.download = nil
	if job != nil {
		if job.cancel != nil {
			job.cancel()
		}
		_ = os.Remove(job.part)
		_ = os.Remove(job.path)
	}
	if vs.phase == nvPhaseDownloading || vs.phase == nvPhaseConfirming {
		vs.phase = nvPhaseError
		if strings.TrimSpace(vs.errMsg) == "" {
			vs.errMsg = a.t("preview.video_download_canceled")
		}
		vs.pendingSeek = 0
		vs.pendingPlay = false
		vs.playingWanted = false
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) retryNativeVideo(pt *PreviewTab, vs *nativeVideoState) {
	if pt == nil || vs == nil || pt.nativeVideo != vs || vs.phase != nvPhaseError {
		return
	}
	resume, resumePlay := vs.resumePos, vs.resumePlay
	if vs.player != nil {
		vs.player.Close()
		vs.player = nil
	}
	if vs.usingFallback {
		if vs.tempPath == "" {
			vs.usingFallback = false
		} else if _, err := os.Stat(vs.tempPath); err != nil {
			_ = os.Remove(vs.tempPath)
			vs.tempPath = ""
			vs.usingFallback = false
		}
	}
	vs.phase = nvPhaseLoading
	vs.errMsg = ""
	vs.errUnsupported = false
	vs.errFramework = false
	vs.pendingSeek = resume
	vs.pendingPlay = resumePlay
	vs.playingWanted = false
	vs.lastPos = resume
	a.openNativeVideoCurrentSource(pt, vs)
}

func (a *App) downloadNativeVideoFromError(pt *PreviewTab, vs *nativeVideoState) {
	if pt == nil || vs == nil || pt.nativeVideo != vs || vs.phase != nvPhaseError {
		return
	}
	if vs.hostID == provider.LocalHostID || vs.usingFallback || vs.download != nil || vs.errUnsupported {
		return
	}
	if vs.resumePos == 0 && vs.lastPos > 0 {
		vs.resumePos = vs.lastPos
	}
	vs.errMsg = ""
	if !a.beginNativeVideoFallback(pt, vs) {
		vs.phase = nvPhaseError
	}
}

func (a *App) toggleNativeVideoPlay(pt *PreviewTab, vs *nativeVideoState) {
	if vs == nil || vs.player == nil || vs.phase != nvPhaseLoading {
		return
	}
	p := vs.player
	if p.Ended() {
		p.Seek(0)
		vs.lastPos = 0
		p.Play()
		vs.playingWanted = true
	} else if p.Playing() {
		p.Pause()
		vs.playingWanted = false
	} else {
		p.Play()
		vs.playingWanted = true
	}
	a.pokeNativeVideoControls(vs, time.Now())
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) nativeVideoSkip(pt *PreviewTab, vs *nativeVideoState, delta time.Duration) {
	if vs == nil || vs.player == nil || vs.phase != nvPhaseLoading {
		return
	}
	dur := vs.player.Duration()
	pos := vs.player.Position()
	var target time.Duration
	if dur > 0 {
		target = pos + delta
		if target < 0 {
			target = 0
		}
		if target > dur {
			target = dur
		}
	} else if delta < 0 && pos > 0 {
		target = 0
	} else {
		return
	}
	vs.player.Seek(target)
	vs.lastPos = target
	a.pokeNativeVideoControls(vs, time.Now())
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) setNativeVideoRate(pt *PreviewTab, vs *nativeVideoState, rate float64) {
	valid := false
	for _, r := range nativeVideoRates {
		if r == rate {
			valid = true
			break
		}
	}
	if !valid {
		return
	}
	a.videoRate = rate
	if vs != nil && vs.player != nil {
		vs.player.SetRate(rate)
	}
	if vs != nil {
		a.pokeNativeVideoControls(vs, time.Now())
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) setNativeVideoVolume(pt *PreviewTab, vs *nativeVideoState, volume float64) {
	volume = clampFloat32(volume, 0, 1)
	a.videoVolume = volume
	a.videoVolumeSet = true
	if volume > 0 {
		a.videoMuted = false
	}
	if vs != nil && vs.player != nil {
		vs.player.SetVolume(volume)
		vs.player.SetMuted(a.videoMuted)
	}
	if vs != nil {
		a.pokeNativeVideoControls(vs, time.Now())
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) toggleNativeVideoMute(pt *PreviewTab, vs *nativeVideoState) {
	if a.videoMuted || a.nativeVideoVolumeValue() <= 0 {
		a.videoMuted = false
		if a.nativeVideoVolumeValue() <= 0 {
			a.videoVolume = 1
			a.videoVolumeSet = true
			if vs != nil && vs.player != nil {
				vs.player.SetVolume(1)
			}
		}
	} else {
		a.videoMuted = true
	}
	if vs != nil && vs.player != nil {
		vs.player.SetMuted(a.videoMuted)
	}
	if vs != nil {
		a.pokeNativeVideoControls(vs, time.Now())
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) pokeNativeVideoControls(vs *nativeVideoState, now time.Time) {
	if vs == nil {
		return
	}
	vs.controlsUntil = now.Add(nativeVideoControlsHideDelay)
}

func (a *App) focusNativeVideo(vs *nativeVideoState, fullscreen bool) {
	if vs == nil {
		return
	}
	if fullscreen {
		vs.fullscreenFocus.Focus()
	} else {
		vs.focusRegion.Focus()
	}
}

func (a *App) nativeVideoInput(pt *PreviewTab, vs *nativeVideoState, ev ui.InputEvent, fullscreen bool) bool {
	if vs == nil || ev.Kind != ui.InputKeyDown || ev.Mods != 0 {
		return false
	}
	if vs.phase == nvPhaseDownloading || vs.phase == nvPhaseConfirming {
		if ev.Key == ui.KeyEscape && fullscreen && !ev.Repeat {
			a.exitNativeVideoFullscreen(pt, true)
			return true
		}
		return false
	}
	switch ev.Key {
	case ui.KeySpace:
		if !ev.Repeat {
			a.toggleNativeVideoPlay(pt, vs)
		}
		return true
	case ui.KeyLeft:
		a.nativeVideoSkip(pt, vs, -10*time.Second)
		return true
	case ui.KeyRight:
		a.nativeVideoSkip(pt, vs, 10*time.Second)
		return true
	case ui.KeyUp:
		a.setNativeVideoVolume(pt, vs, a.nativeVideoShownVolume()+0.1)
		return true
	case ui.KeyDown:
		a.setNativeVideoVolume(pt, vs, a.nativeVideoShownVolume()-0.1)
		return true
	case ui.KeyM:
		if !ev.Repeat {
			a.toggleNativeVideoMute(pt, vs)
		}
		return true
	case ui.KeyF:
		if !ev.Repeat {
			a.toggleNativeVideoFullscreen(pt)
		}
		return true
	case ui.KeyEscape:
		if fullscreen && !ev.Repeat {
			a.exitNativeVideoFullscreen(pt, true)
			return true
		}
		return false
	}
	switch ev.Code {
	case ui.CodeDigit1:
		a.setNativeVideoRate(pt, vs, nativeVideoRates[0])
		return true
	case ui.CodeDigit2:
		a.setNativeVideoRate(pt, vs, nativeVideoRates[1])
		return true
	case ui.CodeDigit3:
		a.setNativeVideoRate(pt, vs, nativeVideoRates[2])
		return true
	case ui.CodeDigit4:
		a.setNativeVideoRate(pt, vs, nativeVideoRates[3])
		return true
	case ui.CodeDigit5:
		a.setNativeVideoRate(pt, vs, nativeVideoRates[4])
		return true
	case ui.CodeDigit6:
		a.setNativeVideoRate(pt, vs, nativeVideoRates[5])
		return true
	}
	return false
}

// nativeVideoHasFocus reports whether any native video player currently owns
// keyboard focus, including the fullscreen overlay.
func (a *App) nativeVideoHasFocus(c *ui.Context) bool {
	for _, dirTab := range a.allTabs() {
		if dirTab == nil {
			continue
		}
		if pt := dirTab.GalleryPreview; pt != nil && pt.nativeVideo != nil {
			vs := pt.nativeVideo
			if vs.focusRegion.Focused(c) || vs.fullscreenFocus.Focused(c) {
				return true
			}
		}
		if dirTab.PreviewRoot == nil {
			continue
		}
		found := false
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if found || pt == nil || pt.nativeVideo == nil {
				return
			}
			vs := pt.nativeVideo
			if vs.focusRegion.Focused(c) || vs.fullscreenFocus.Focused(c) {
				found = true
			}
		})
		if found {
			return true
		}
	}
	return false
}

func (a *App) nativeVideoShownVolume() float64 {
	if a.videoMuted {
		return 0
	}
	return a.nativeVideoVolumeValue()
}

func (a *App) enterNativeVideoFullscreen(pt *PreviewTab) {
	if pt == nil || pt.nativeVideo == nil {
		return
	}
	vs := pt.nativeVideo
	if vs.phase == nvPhaseError || vs.phase == nvPhaseDownloading || vs.player == nil {
		return
	}
	if prev := a.videoFullscreen; prev != nil && prev != pt {
		a.exitNativeVideoFullscreen(prev, false)
	}
	vs.fullscreen = true
	vs.fullscreenFocusPending = true
	a.pokeNativeVideoControls(vs, time.Now())
	a.videoFullscreen = pt
	if a.win != nil {
		a.win.SetFullScreen(true)
		a.win.Invalidate()
	}
}

func (a *App) exitNativeVideoFullscreen(pt *PreviewTab, restoreWindow bool) {
	wasFullscreen := a.videoFullscreen == pt || (pt != nil && pt.nativeVideo != nil && pt.nativeVideo.fullscreen)
	if pt != nil && pt.nativeVideo != nil {
		pt.nativeVideo.fullscreen = false
		pt.nativeVideo.fullscreenFocusPending = false
	}
	if a.videoFullscreen == pt {
		a.videoFullscreen = nil
	}
	if restoreWindow && wasFullscreen && a.win != nil {
		a.win.SetFullScreen(false)
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) toggleNativeVideoFullscreen(pt *PreviewTab) {
	if pt == nil || pt.nativeVideo == nil {
		return
	}
	if pt.nativeVideo.fullscreen {
		a.exitNativeVideoFullscreen(pt, true)
		return
	}
	a.enterNativeVideoFullscreen(pt)
}

func (a *App) onWindowLeftFullScreen() {
	pt := a.videoFullscreen
	if pt == nil {
		return
	}
	if pt.nativeVideo != nil {
		pt.nativeVideo.fullscreen = false
		pt.nativeVideo.fullscreenFocusPending = false
	}
	a.videoFullscreen = nil
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) destroyNativeVideoState(pt *PreviewTab, vs *nativeVideoState) {
	if vs == nil {
		return
	}
	if vs.fullscreen || a.videoFullscreen == pt {
		vs.fullscreen = false
		if a.videoFullscreen == pt {
			a.videoFullscreen = nil
		}
		if a.win != nil {
			a.win.SetFullScreen(false)
		}
	}
	if job := vs.download; job != nil {
		vs.download = nil
		if job.cancel != nil {
			job.cancel()
		}
		_ = os.Remove(job.part)
		_ = os.Remove(job.path)
	}
	if vs.tempPath != "" {
		_ = os.Remove(vs.tempPath)
		vs.tempPath = ""
	}
	if vs.player != nil {
		vs.player.Close()
		vs.player = nil
	}
}

// destroyNativeVideo stops playback, cancels fallback downloads, removes any
// temporary file and exits the fullscreen overlay owned by pt.
func (pt *PreviewTab) destroyNativeVideo() {
	if pt == nil || pt.nativeVideo == nil {
		return
	}
	vs := pt.nativeVideo
	pt.nativeVideo = nil
	if vs.app != nil {
		vs.app.destroyNativeVideoState(pt, vs)
		return
	}
	if vs.player != nil {
		vs.player.Close()
		vs.player = nil
	}
}

// syncNativeVideoLifecycle releases video players for preview tabs that are no
// longer visible (inactive workspace tabs, closed/split-away previews, or the
// metadata inspector replacing the player).
func (a *App) syncNativeVideoLifecycle() {
	visible := a.nativeVideoVisibleSet()
	for _, dirTab := range a.allTabs() {
		if dirTab == nil {
			continue
		}
		if pt := dirTab.GalleryPreview; pt != nil && pt.nativeVideo != nil && !visible[pt] {
			pt.destroyNativeVideo()
		}
		if dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt != nil && pt.nativeVideo != nil && !visible[pt] {
				pt.destroyNativeVideo()
			}
		})
	}
}

func (a *App) nativeVideoVisibleSet() map[*PreviewTab]bool {
	visible := make(map[*PreviewTab]bool)
	if a.videoFullscreen != nil && a.videoFullscreen.nativeVideo != nil {
		visible[a.videoFullscreen] = true
	}
	if a.settingsOpen || a.editorActive {
		return visible
	}
	for _, t := range a.visibleDirTabs() {
		if t == nil {
			continue
		}
		if a.isGalleryActive(t) {
			pt := t.GalleryPreview
			if pt == nil || pt.nativeVideo == nil || pt.ShowInspector || pt.Path == "" || t.galleryPreviewLoading || !t.galleryPreviewDue.IsZero() {
				continue
			}
			if ent, ok := a.selectedEntry(t); ok && ent.HostID == pt.HostID && samePathForHost(ent.HostID, ent.Path, pt.Path) {
				visible[pt] = true
			}
			continue
		}
		if !t.ShowPreview || t.PreviewRoot == nil {
			continue
		}
		t.PreviewRoot.walkPanes(func(pp *PreviewPane) {
			act := pp.activeTab()
			if act == nil || act.nativeVideo == nil || act.Plan.Kind != preview.KindNativeVideo || act.ShowInspector {
				return
			}
			if act.Plan.Entry.IsCloudOnly() {
				return
			}
			follows := act.Path == "" || !act.Pinned
			if follows && (t.browsingSkeletonVisible() || (t.browsingResultsPending() && len(t.Filtered) == 0) || t.ErrMsg != "" || t.DirAccess != nil) {
				return
			}
			visible[act] = true
		})
	}
	return visible
}

func nativeVideoFormatTime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d / time.Second)
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func nativeVideoRateLabel(rate float64) string {
	return strconv.FormatFloat(rate, 'f', -1, 64) + "x"
}

func nativeVideoRuntimeHint() bool {
	return runtime.GOOS == "linux"
}
