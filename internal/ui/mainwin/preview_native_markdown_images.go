package mainwin

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/11ucas/sonar/internal/imageedit"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

const nativeMarkdownImageMaxBytes = 16 << 20

type nativeMarkdownImageEntry struct {
	done chan struct{}
	src  ui.ImageSource
	err  error
}

// getNativeMarkdownImage loads a relative Markdown image once per open
// document. Concurrent callers wait for the same read and decode.
func (a *App) getNativeMarkdownImage(doc *nativeMarkdownDoc, rawURL string) (ui.ImageSource, error) {
	if doc == nil {
		return nil, errors.New("no document")
	}
	key := strings.TrimSpace(rawURL)
	doc.imageMu.Lock()
	if doc.images == nil {
		doc.images = map[string]*nativeMarkdownImageEntry{}
	}
	if e, ok := doc.images[key]; ok {
		doc.imageMu.Unlock()
		<-e.done
		return e.src, e.err
	}
	e := &nativeMarkdownImageEntry{done: make(chan struct{})}
	doc.images[key] = e
	doc.imageMu.Unlock()
	src, err := a.readNativeMarkdownImage(doc, key)
	e.src, e.err = src, err
	close(e.done)
	return src, err
}

func (a *App) readNativeMarkdownImage(doc *nativeMarkdownDoc, rawURL string) (ui.ImageSource, error) {
	if doc == nil || strings.TrimSpace(rawURL) == "" {
		return nil, errors.New("empty image")
	}
	target, err := a.eng.Preview.ResolveRelativeImage(doc.hostID, doc.path, rawURL)
	if err != nil {
		return nil, err
	}
	p, ok := a.eng.Registry.Get(doc.hostID)
	if !ok || p == nil {
		return nil, errors.New("provider unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rc, total, err := p.OpenRead(ctx, target, provider.ReadRange{})
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	if total > nativeMarkdownImageMaxBytes {
		return nil, errors.New("image too large")
	}
	data, err := io.ReadAll(io.LimitReader(rc, nativeMarkdownImageMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > nativeMarkdownImageMaxBytes {
		return nil, errors.New("image too large")
	}
	if strings.EqualFold(filepath.Ext(target), ".svg") {
		if !utf8.Valid(data) {
			return nil, errors.New("invalid svg")
		}
		return ui.ParseSVG(data)
	}
	info := imageedit.Inspect(data)
	if info.Width > 0 && info.Height > 0 {
		if int64(info.Width)*int64(info.Height) > imageedit.MaxPixels || info.Width > imageedit.MaxSide || info.Height > imageedit.MaxSide {
			return nil, errors.New("image too large")
		}
		if bm, _, _, derr := decodeNativeImageBitmap(ctx, data, info.Width, info.Height, 1600); derr == nil && bm != nil {
			return bm, nil
		}
	}
	return ui.DecodeBitmap(data)
}

// requestNativeMarkdownImage starts loading a rich-text image in the
// background and patches the attachment once it is decoded. The UI thread
// rebuilds and invalidates on completion.
func (a *App) requestNativeMarkdownImage(pt *PreviewTab, doc *nativeMarkdownDoc, rawURL string) {
	if pt == nil || doc == nil || rawURL == "" || a.win == nil {
		return
	}
	key := strings.TrimSpace(rawURL)
	doc.imageMu.Lock()
	if doc.images == nil {
		doc.images = map[string]*nativeMarkdownImageEntry{}
	}
	if doc.imageRequested == nil {
		doc.imageRequested = map[string]bool{}
	}
	if doc.imageRequested[key] {
		doc.imageMu.Unlock()
		return
	}
	doc.imageRequested[key] = true
	doc.imageMu.Unlock()
	go func() {
		src, err := a.getNativeMarkdownImage(doc, key)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if pt.nativeMarkdown != doc || err != nil || src == nil {
				return
			}
			if a.patchNativeMarkdownRichImage(doc, key, src) {
				doc.richClean = doc.richDoc.Text()
			}
			a.win.Invalidate()
		})
	}()
}

// patchNativeMarkdownRichImage replaces placeholder attachments with the
// loaded bitmap. The Markdown source is unchanged by this visual update.
func (a *App) patchNativeMarkdownRichImage(doc *nativeMarkdownDoc, rawURL string, src ui.ImageSource) bool {
	if doc == nil || doc.richDoc == nil || src == nil {
		return false
	}
	txt := doc.richDoc.Text()
	type span struct{ start, end int }
	var spans []span
	url := strings.TrimSpace(rawURL)
	for start, p := range txt.Paragraphs() {
		off := start
		for _, r := range p.Runs {
			if r.Attributes.Attachment != nil && strings.TrimSpace(r.Attributes.Attachment.URL) == url {
				runeIdx := 0
				for _, ch := range r.Text {
					if ch == richtext.ObjectReplacement {
						spans = append(spans, span{start: off + runeIdx, end: off + runeIdx + 1})
					}
					runeIdx++
				}
			}
			off += utf8.RuneCountInString(r.Text)
		}
	}
	if len(spans) == 0 {
		return false
	}
	doc.richDoc.Edit(func(e *richtext.Edit) {
		for _, sp := range spans {
			e.Format(sp.start, sp.end, func(attrs *richtext.Attributes) {
				if attrs.Attachment == nil || strings.TrimSpace(attrs.Attachment.URL) != url {
					return
				}
				next := *attrs.Attachment
				next.Image = src
				attrs.Attachment = &next
			})
		}
	})
	return true
}
