package mainwin

import (
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/flac"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/mp4"
	_ "github.com/egoist/mygo/audio/vorbis"
	"github.com/egoist/mygo/ui"
)

var nativeAudioRates = []float64{0.5, 0.75, 1, 1.25, 1.5, 2}

type nativeAudioPhase uint8

const (
	naPhaseLoading nativeAudioPhase = iota
	naPhaseReady
	naPhaseError
)

// nativeAudioPlayer is the slice of *audio.Player the preview manages. It is
// an interface so tests can drive the state machine with a fake player.
type nativeAudioPlayer interface {
	Playing() bool
	Ended() bool
	Duration() time.Duration
	Position() time.Duration
	Play()
	Pause()
	Seek(time.Duration)
	SetRate(float64)
	SetVolume(float64)
	BufferedFraction() float32
	Err() error
	Close()
}

// nativeAudioDecoder records decoder and source errors that package audio
// otherwise treats as a silent end of stream, and closes the byte source when
// the player closes.
type nativeAudioDecoder struct {
	audio.Decoder
	src nativeAudioSource
	mu  sync.Mutex
	err error
}

func (d *nativeAudioDecoder) Read(buf []float32) (int, error) {
	n, err := d.Decoder.Read(buf)
	if err != nil && err != io.EOF {
		d.setErr(err)
	}
	return n, err
}

func (d *nativeAudioDecoder) SetPosition(frame int64) error {
	if err := d.Decoder.SetPosition(frame); err != nil {
		d.setErr(err)
		return err
	}
	return nil
}

func (d *nativeAudioDecoder) Close() error { return d.src.Close() }

func (d *nativeAudioDecoder) setErr(err error) {
	if err == nil {
		return
	}
	d.mu.Lock()
	if d.err == nil {
		d.err = err
	}
	d.mu.Unlock()
}

func (d *nativeAudioDecoder) Err() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.err
}

type mygoNativeAudioPlayer struct {
	p     *audio.Player
	src   nativeAudioSource
	dec   *nativeAudioDecoder
	ended atomic.Bool
}

func newMygoNativeAudioPlayer(p *audio.Player, src nativeAudioSource, dec *nativeAudioDecoder) *mygoNativeAudioPlayer {
	w := &mygoNativeAudioPlayer{p: p, src: src, dec: dec}
	p.OnEnd(func() { w.ended.Store(true) })
	return w
}

func (w *mygoNativeAudioPlayer) Playing() bool             { return w.p.Playing() }
func (w *mygoNativeAudioPlayer) Ended() bool               { return w.ended.Load() }
func (w *mygoNativeAudioPlayer) Duration() time.Duration   { return w.p.Duration() }
func (w *mygoNativeAudioPlayer) Position() time.Duration   { return w.p.Position() }
func (w *mygoNativeAudioPlayer) Play()                     { w.ended.Store(false); w.p.Play() }
func (w *mygoNativeAudioPlayer) Pause()                    { w.p.Pause() }
func (w *mygoNativeAudioPlayer) Seek(d time.Duration)      { w.ended.Store(false); w.p.Seek(d) }
func (w *mygoNativeAudioPlayer) SetVolume(v float64)       { w.p.SetVolume(v) }
func (w *mygoNativeAudioPlayer) BufferedFraction() float32 { return w.src.BufferedFraction() }
func (w *mygoNativeAudioPlayer) Err() error                { return w.dec.Err() }
func (w *mygoNativeAudioPlayer) Close()                    { w.p.Close() }

func (w *mygoNativeAudioPlayer) SetRate(rate float64) {
	if rate <= 0 || rate == 1 {
		w.p.SetSpeed(1)
		w.p.SetPreservesPitch(false)
		return
	}
	w.p.SetPreservesPitch(true)
	w.p.SetSpeed(rate)
}

// nativeAudioState backs one native audio preview tab. Playback methods are
// called on the UI thread only.
type nativeAudioState struct {
	app    *App
	hostID provider.HostID
	path   string
	entry  provider.Entry
	gen    uint64
	cancel context.CancelFunc

	player nativeAudioPlayer
	phase  nativeAudioPhase
	errMsg string

	focusRegion ui.Handle
	stageWidth  float32
	seekWidth   float32
	scrubbing   bool
	scrubRatio  float32
	volumeDrag  bool
}

func (a *App) nativeAudioRateValue() float64 {
	if a.audioRate > 0 {
		return a.audioRate
	}
	return 1
}

func (a *App) nativeAudioVolumeValue() float64 {
	if a.audioVolumeSet {
		return clampFloat32(a.audioVolume, 0, 1)
	}
	return 1
}

func (a *App) nativeAudioSavedVolume() float64 {
	if a.audioSavedVolume > 0 {
		return clampFloat32(a.audioSavedVolume, 0, 1)
	}
	if v := a.nativeAudioVolumeValue(); v > 0 {
		return v
	}
	return 1
}

func (a *App) nativeAudioEffectiveVolume() float64 {
	if a.audioMuted {
		return 0
	}
	return a.nativeAudioVolumeValue()
}

func (a *App) nativeAudioShownVolume() float64 {
	if a.audioMuted {
		return 0
	}
	return a.nativeAudioVolumeValue()
}

func (a *App) applyNativeAudioPrefs(p nativeAudioPlayer) {
	if p == nil {
		return
	}
	p.SetRate(a.nativeAudioRateValue())
	p.SetVolume(a.nativeAudioEffectiveVolume())
}

func (a *App) openNativeAudioSource(ctx context.Context, ent provider.Entry) (nativeAudioSource, error) {
	if ent.HostID == provider.LocalHostID || ent.HostID == "" {
		f, err := os.Open(ent.Path)
		if err != nil {
			return nil, err
		}
		return &localAudioSource{f: f}, nil
	}
	if a.eng == nil || a.eng.Registry == nil {
		return nil, errors.New("provider registry unavailable")
	}
	p, ok := a.eng.Registry.Get(ent.HostID)
	if !ok || p == nil {
		return nil, errors.New("provider unavailable")
	}
	size := ent.Size
	if size <= 0 {
		if st, err := p.Stat(ctx, ent.Path); err == nil && st.Size > 0 {
			size = st.Size
		}
	}
	return newRemoteAudioSource(ctx, p, ent.Path, size), nil
}

func (a *App) openNativeAudioPlayer(ctx context.Context, ent provider.Entry) (nativeAudioPlayer, error) {
	if a.audioOpenFn != nil {
		return a.audioOpenFn(ent)
	}
	src, err := a.openNativeAudioSource(ctx, ent)
	if err != nil {
		return nil, err
	}
	dec, _, err := audio.NewDecoder(src)
	if err != nil {
		_ = src.Close()
		return nil, err
	}
	tracked := &nativeAudioDecoder{Decoder: dec, src: src}
	p := audio.NewPlayer(tracked)
	return newMygoNativeAudioPlayer(p, src, tracked), nil
}

func (a *App) startNativeAudioLoad(pt *PreviewTab, ent provider.Entry, gen uint64) {
	if pt == nil {
		return
	}
	entPath := ent.Path
	if entPath == "" {
		entPath = pt.Path
	}
	ent.Path = entPath
	pt.destroyNativeAudio()
	ctx, cancel := context.WithCancel(context.Background())
	vs := &nativeAudioState{
		app:    a,
		hostID: ent.HostID,
		path:   entPath,
		entry:  ent,
		gen:    gen,
		cancel: cancel,
		phase:  naPhaseLoading,
	}
	pt.nativeAudio = vs
	if a.win == nil {
		p, err := a.openNativeAudioPlayer(ctx, ent)
		a.installNativeAudio(pt, vs, gen, p, err)
		return
	}
	win := a.win
	go func() {
		p, err := a.openNativeAudioPlayer(ctx, ent)
		if win == nil {
			if p != nil {
				p.Close()
			}
			return
		}
		win.Update(func() {
			a.installNativeAudio(pt, vs, gen, p, err)
		})
	}()
}

func (a *App) installNativeAudio(pt *PreviewTab, vs *nativeAudioState, gen uint64, p nativeAudioPlayer, err error) {
	if pt == nil || pt.nativeAudio != vs || pt.LoadGen != gen {
		if p != nil {
			p.Close()
		}
		return
	}
	if err != nil {
		if vs.cancel != nil {
			vs.cancel()
		}
		vs.phase = naPhaseError
		vs.errMsg = err.Error()
		vs.player = nil
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	vs.player = p
	vs.phase = naPhaseReady
	vs.errMsg = ""
	a.applyNativeAudioPrefs(p)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) ensureNativeAudioForView(pt *PreviewTab) {
	if pt == nil || pt.Plan.Kind != preview.KindNativeAudio {
		return
	}
	if pt.nativeAudio != nil {
		return
	}
	a.startNativeAudioLoad(pt, pt.Plan.Entry, pt.LoadGen)
}

func (a *App) handleNativeAudioError(pt *PreviewTab, vs *nativeAudioState, err error) {
	if pt == nil || vs == nil || pt.nativeAudio != vs {
		return
	}
	if err == nil {
		err = errors.New("playback failed")
	}
	if vs.cancel != nil {
		vs.cancel()
	}
	if vs.player != nil {
		vs.player.Close()
		vs.player = nil
	}
	vs.phase = naPhaseError
	vs.errMsg = err.Error()
	vs.scrubbing = false
	vs.volumeDrag = false
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) retryNativeAudio(pt *PreviewTab) {
	if pt == nil || pt.Plan.Kind != preview.KindNativeAudio {
		return
	}
	a.startNativeAudioLoad(pt, pt.Plan.Entry, pt.LoadGen)
}

func (a *App) toggleNativeAudioPlay(pt *PreviewTab, vs *nativeAudioState) {
	if vs == nil || vs.player == nil || vs.phase != naPhaseReady {
		return
	}
	p := vs.player
	if p.Ended() {
		p.Seek(0)
		a.pauseOtherNativeAudio(vs)
		p.Play()
	} else if p.Playing() {
		p.Pause()
	} else {
		a.pauseOtherNativeAudio(vs)
		p.Play()
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) pauseOtherNativeAudio(keep *nativeAudioState) {
	pause := func(other *nativeAudioState) {
		if other == nil || other == keep || other.player == nil || other.phase != naPhaseReady {
			return
		}
		if other.player.Playing() {
			other.player.Pause()
		}
	}
	for _, dirTab := range a.allTabs() {
		if dirTab == nil {
			continue
		}
		if gp := dirTab.GalleryPreview; gp != nil && gp.nativeAudio != nil {
			pause(gp.nativeAudio)
		}
		if dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, other *PreviewTab) {
			if other != nil && other.nativeAudio != nil {
				pause(other.nativeAudio)
			}
		})
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) nativeAudioSkip(vs *nativeAudioState, delta time.Duration) {
	if vs == nil || vs.player == nil || vs.phase != naPhaseReady {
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
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) setNativeAudioRate(vs *nativeAudioState, rate float64) {
	valid := false
	for _, r := range nativeAudioRates {
		if r == rate {
			valid = true
			break
		}
	}
	if !valid {
		return
	}
	a.audioRate = rate
	if vs != nil && vs.player != nil {
		vs.player.SetRate(rate)
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) setNativeAudioVolume(vs *nativeAudioState, volume float64) {
	volume = clampFloat32(volume, 0, 1)
	a.audioVolume = volume
	a.audioVolumeSet = true
	if volume > 0 {
		a.audioMuted = false
		a.audioSavedVolume = volume
	}
	if vs != nil && vs.player != nil {
		vs.player.SetVolume(a.nativeAudioEffectiveVolume())
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) toggleNativeAudioMute(vs *nativeAudioState) {
	if a.audioMuted || a.nativeAudioVolumeValue() <= 0 {
		a.audioMuted = false
		if a.nativeAudioVolumeValue() <= 0 {
			a.audioVolume = a.nativeAudioSavedVolume()
			a.audioVolumeSet = true
		}
	} else {
		if v := a.nativeAudioVolumeValue(); v > 0 {
			a.audioSavedVolume = v
		}
		a.audioMuted = true
	}
	if vs != nil && vs.player != nil {
		vs.player.SetVolume(a.nativeAudioEffectiveVolume())
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) nativeAudioInput(pt *PreviewTab, vs *nativeAudioState, ev ui.InputEvent) bool {
	if vs == nil || ev.Kind != ui.InputKeyDown || ev.Mods != 0 {
		return false
	}
	if vs.phase != naPhaseReady || vs.player == nil {
		return false
	}
	switch ev.Key {
	case ui.KeySpace:
		if !ev.Repeat {
			a.toggleNativeAudioPlay(pt, vs)
		}
		return true
	case ui.KeyLeft:
		a.nativeAudioSkip(vs, -10*time.Second)
		return true
	case ui.KeyRight:
		a.nativeAudioSkip(vs, 10*time.Second)
		return true
	case ui.KeyUp:
		a.setNativeAudioVolume(vs, a.nativeAudioVolumeValue()+0.1)
		return true
	case ui.KeyDown:
		a.setNativeAudioVolume(vs, a.nativeAudioVolumeValue()-0.1)
		return true
	case ui.KeyM:
		if !ev.Repeat {
			a.toggleNativeAudioMute(vs)
		}
		return true
	}
	switch ev.Code {
	case ui.CodeDigit1:
		a.setNativeAudioRate(vs, nativeAudioRates[0])
		return true
	case ui.CodeDigit2:
		a.setNativeAudioRate(vs, nativeAudioRates[1])
		return true
	case ui.CodeDigit3:
		a.setNativeAudioRate(vs, nativeAudioRates[2])
		return true
	case ui.CodeDigit4:
		a.setNativeAudioRate(vs, nativeAudioRates[3])
		return true
	case ui.CodeDigit5:
		a.setNativeAudioRate(vs, nativeAudioRates[4])
		return true
	case ui.CodeDigit6:
		a.setNativeAudioRate(vs, nativeAudioRates[5])
		return true
	}
	return false
}

func (a *App) focusNativeAudio(vs *nativeAudioState) {
	if vs == nil {
		return
	}
	vs.focusRegion.Focus()
}

func (a *App) nativeAudioHasFocus(c *ui.Context) bool {
	for _, dirTab := range a.allTabs() {
		if dirTab == nil {
			continue
		}
		if pt := dirTab.GalleryPreview; pt != nil && pt.nativeAudio != nil && pt.nativeAudio.focusRegion.Focused(c) {
			return true
		}
		if dirTab.PreviewRoot == nil {
			continue
		}
		found := false
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if !found && pt != nil && pt.nativeAudio != nil && pt.nativeAudio.focusRegion.Focused(c) {
				found = true
			}
		})
		if found {
			return true
		}
	}
	return false
}

func (pt *PreviewTab) destroyNativeAudio() {
	if pt == nil || pt.nativeAudio == nil {
		return
	}
	vs := pt.nativeAudio
	pt.nativeAudio = nil
	if vs.cancel != nil {
		vs.cancel()
		vs.cancel = nil
	}
	if vs.player != nil {
		vs.player.Close()
		vs.player = nil
	}
}

func (a *App) syncNativeAudioLifecycle() {
	visible := a.nativeAudioVisibleSet()
	for _, dirTab := range a.allTabs() {
		if dirTab == nil {
			continue
		}
		if pt := dirTab.GalleryPreview; pt != nil && pt.nativeAudio != nil && !visible[pt] {
			pt.destroyNativeAudio()
		}
		if dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt != nil && pt.nativeAudio != nil && !visible[pt] {
				pt.destroyNativeAudio()
			}
		})
	}
}

func (a *App) nativeAudioVisibleSet() map[*PreviewTab]bool {
	visible := make(map[*PreviewTab]bool)
	if a.settingsOpen || a.editorActive {
		return visible
	}
	for _, t := range a.visibleDirTabs() {
		if t == nil {
			continue
		}
		if a.isGalleryActive(t) {
			pt := t.GalleryPreview
			if pt == nil || pt.nativeAudio == nil || pt.Path == "" || t.galleryPreviewLoading || !t.galleryPreviewDue.IsZero() {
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
			if act == nil || act.nativeAudio == nil || act.Plan.Kind != preview.KindNativeAudio {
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
