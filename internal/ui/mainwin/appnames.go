package mainwin

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
)

const (
	defaultAppNameCacheCap = 4096
	appNameWorkerCount     = 4
	appNameQueueCap        = 512
	maxAppMetaFileBytes    = 2 << 20 // 2 MiB guard against malformed/huge files
)

type appNameKey struct {
	path  string
	modNs int64
	lang  string
	kind  string // "macapp" | "desktop"
}

type appNameJob struct {
	key       appNameKey
	fallback  string
	resolveFn func() string
}

type appNameCache struct {
	mu             sync.RWMutex
	maxEntries     int
	entries        map[appNameKey]string
	order          []appNameKey
	inflight       map[appNameKey]bool
	onReady        func()
	notifyTimer    *time.Timer
	jobs           chan appNameJob
	workersStarted bool
	closed         bool
}

func newAppNameCache(maxEntries int, onReady func()) *appNameCache {
	if maxEntries <= 0 {
		maxEntries = defaultAppNameCacheCap
	}
	return &appNameCache{
		maxEntries: maxEntries,
		entries:    make(map[appNameKey]string, 64),
		order:      make([]appNameKey, 0, 64),
		inflight:   make(map[appNameKey]bool),
		onReady:    onReady,
		jobs:       make(chan appNameJob, appNameQueueCap),
	}
}

func (c *appNameCache) SetOnReady(fn func()) {
	c.mu.Lock()
	c.onReady = fn
	if fn == nil && c.notifyTimer != nil {
		c.notifyTimer.Stop()
		c.notifyTimer = nil
	}
	c.mu.Unlock()
}

// Close shuts down background workers and cancels any pending UI notification timer.
func (c *appNameCache) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.onReady = nil
	if c.notifyTimer != nil {
		c.notifyTimer.Stop()
		c.notifyTimer = nil
	}
	close(c.jobs)
	c.mu.Unlock()
}

func (c *appNameCache) startWorkersLocked() {
	if c.workersStarted || c.closed {
		return
	}
	c.workersStarted = true
	for range appNameWorkerCount {
		go c.workerLoop()
	}
}

func (c *appNameCache) workerLoop() {
	for job := range c.jobs {
		resolved := job.resolveFn()

		c.mu.Lock()
		delete(c.inflight, job.key)
		if !c.closed {
			c.insertLocked(job.key, resolved)
			if resolved != "" && resolved != job.fallback {
				c.scheduleNotifyLocked()
			}
		}
		c.mu.Unlock()
	}
}

func (c *appNameCache) insertLocked(key appNameKey, val string) {
	if _, exists := c.entries[key]; exists {
		c.entries[key] = val
		return
	}
	if len(c.entries) >= c.maxEntries && len(c.order) > 0 {
		evictCount := max(1, c.maxEntries/4)
		if evictCount > len(c.order) {
			evictCount = len(c.order)
		}
		for _, oldKey := range c.order[:evictCount] {
			delete(c.entries, oldKey)
		}
		// Copy remaining keys to a fresh slice header so evicted keys can be GC'd.
		remaining := make([]appNameKey, len(c.order)-evictCount, c.maxEntries)
		copy(remaining, c.order[evictCount:])
		c.order = remaining
	}
	c.entries[key] = val
	c.order = append(c.order, key)
}

func (c *appNameCache) scheduleNotifyLocked() {
	if c.closed || c.onReady == nil || c.notifyTimer != nil {
		return
	}
	c.notifyTimer = time.AfterFunc(40*time.Millisecond, func() {
		c.mu.Lock()
		c.notifyTimer = nil
		if c.closed {
			c.mu.Unlock()
			return
		}
		cb := c.onReady
		c.mu.Unlock()
		if cb != nil {
			cb()
		}
	})
}

func (c *appNameCache) Get(key appNameKey, fallback string, syncLoad bool, resolveFn func() string) string {
	// Fast read-only path (99.9% of render frames): RLock avoids write-lock contention.
	c.mu.RLock()
	if val, ok := c.entries[key]; ok {
		c.mu.RUnlock()
		if val != "" {
			return val
		}
		return fallback
	}
	c.mu.RUnlock()

	if syncLoad {
		resolved := resolveFn()
		c.mu.Lock()
		if !c.closed {
			c.insertLocked(key, resolved)
		}
		c.mu.Unlock()
		if resolved != "" {
			return resolved
		}
		return fallback
	}

	c.mu.Lock()
	if val, ok := c.entries[key]; ok {
		c.mu.Unlock()
		if val != "" {
			return val
		}
		return fallback
	}
	if !c.closed && !c.inflight[key] {
		c.startWorkersLocked()
		job := appNameJob{key: key, fallback: fallback, resolveFn: resolveFn}
		select {
		case c.jobs <- job:
			c.inflight[key] = true
		default:
			// Queue full during massive burst; fall back cleanly and retry on a later frame.
		}
	}
	c.mu.Unlock()
	return fallback
}

func stripSuffixFold(name, suffix string) string {
	if len(name) > len(suffix) && strings.EqualFold(name[len(name)-len(suffix):], suffix) {
		return name[:len(name)-len(suffix)]
	}
	return name
}

func readFileLimited(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if st.IsDir() || st.Size() > maxBytes {
		return nil, errors.New("file too large or directory")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, errors.New("file exceeds size limit")
	}
	return data, nil
}

// entryDisplayName returns the human-friendly display name for a file/folder entry:
//   - macOS local .app bundles: localized display name (InfoPlist.loctable / <lang>.lproj/InfoPlist.strings),
//     falling back to the bundle filename with ".app" stripped.
//   - Windows local .lnk shortcuts: filename with ".lnk" stripped (keeping .exe/.msi intact).
//   - Linux local .desktop entries: localized Name[...] / Name from [Desktop Entry], falling back to
//     the filename with ".desktop" stripped.
//   - All other entries: ent.Name verbatim.
func (a *App) entryDisplayName(ent provider.Entry) string {
	if ent.Name == "" {
		return ""
	}
	if a.isAndroidShare(ent.HostID) {
		if item, ok := a.advertisedFavoriteItemForHostPath(ent.HostID, ent.Path); ok {
			return a.favoriteDisplayLabelForHost(ent.HostID, item)
		}
	}
	if ent.CloudAppDir() && ent.HostID == provider.LocalHostID && a.icloudStatus.Available {
		lang := i18n.LangEN
		if a.tr != nil {
			lang = a.tr.Lang()
		}
		if app, ok := icloud.MatchAppContainerRoot(a.icloudStatus.MobileDocsDir, ent.Path, lang); ok && app.DisplayName != "" {
			return app.DisplayName
		}
	}

	if a.isLocalMacApp(ent) {
		fallback := stripSuffixFold(strings.TrimRight(ent.Name, "/\\"), ".app")
		if ent.Path == "" || a.appNames == nil {
			return fallback
		}
		lang := i18n.LangEN
		if a.tr != nil {
			lang = a.tr.Lang()
		}
		path := ent.Path
		key := appNameKey{
			path:  path,
			modNs: ent.ModTime.UnixNano(),
			lang:  lang,
			kind:  "macapp",
		}
		return a.appNames.Get(key, fallback, a.win == nil, func() string {
			return resolveMacAppLocalizedName(path, lang)
		})
	}

	if a.isLocalWinApp(ent) && strings.EqualFold(filepath.Ext(ent.Name), ".lnk") {
		return stripSuffixFold(ent.Name, ".lnk")
	}

	if a.isLocalLinuxDesktopApp(ent) {
		fallback := stripSuffixFold(ent.Name, ".desktop")
		if ent.Path == "" || a.appNames == nil {
			return fallback
		}
		lang := i18n.LangEN
		if a.tr != nil {
			lang = a.tr.Lang()
		}
		path := ent.Path
		key := appNameKey{
			path:  path,
			modNs: ent.ModTime.UnixNano(),
			lang:  lang,
			kind:  "desktop",
		}
		return a.appNames.Get(key, fallback, a.win == nil, func() string {
			data, err := readFileLimited(path, maxAppMetaFileBytes)
			if err != nil {
				return ""
			}
			return parseDesktopEntryName(data, lang)
		})
	}

	return ent.Name
}

// entryMatchesFilter reports whether an entry matches a lowercased inline filter query,
// matching both its raw filename (ent.Name) and localized display name.
func (a *App) entryMatchesFilter(ent provider.Entry, lowerQuery string) bool {
	if lowerQuery == "" {
		return true
	}
	if strings.Contains(strings.ToLower(ent.Name), lowerQuery) {
		return true
	}
	disp := a.entryDisplayName(ent)
	if disp != ent.Name && strings.Contains(strings.ToLower(disp), lowerQuery) {
		return true
	}
	for _, tag := range ent.NativeTags {
		if strings.Contains(strings.ToLower(tag.Name), lowerQuery) {
			return true
		}
	}
	return false
}

func (a *App) previewTabTitle(pt *PreviewTab) string {
	if pt == nil {
		return "Untitled"
	}
	if pt.DisplayTitle != "" {
		return pt.DisplayTitle
	}
	if pt.Plan.Entry.Name != "" {
		return a.entryDisplayName(pt.Plan.Entry)
	}
	return pt.Title()
}

func cleanAppDisplayName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "$(") || strings.Contains(s, "${") {
		return ""
	}
	if strings.ContainsAny(s, "/\\\x00\r\n") {
		return ""
	}
	s = stripSuffixFold(s, ".app")
	return strings.TrimSpace(s)
}

func resolveMacAppLocalizedName(appPath, lang string) string {
	resDir := filepath.Join(appPath, "Contents", "Resources")

	var loctableLocales []string
	var lprojDirs []string
	if lang == i18n.LangZH {
		loctableLocales = []string{"zh_CN", "zh-Hans", "zh-Hans-CN", "zh-Hans_CN", "zh"}
		lprojDirs = []string{"zh-Hans.lproj", "zh_CN.lproj", "zh-Hans-CN.lproj", "zh.lproj", "Chinese.lproj"}
	} else {
		loctableLocales = []string{"en", "en_US", "en_GB", "Base"}
		lprojDirs = []string{"en.lproj", "en_US.lproj", "English.lproj", "Base.lproj"}
	}

	// 1. Modern macOS (Ventura+) built-in & localized apps: Contents/Resources/InfoPlist.loctable
	if data, err := readFileLimited(filepath.Join(resDir, "InfoPlist.loctable"), maxAppMetaFileBytes); err == nil && len(data) > 0 {
		if name := extractNameFromLoctable(data, loctableLocales); name != "" {
			return name
		}
	}

	// 2. Standard macOS localization bundles: Contents/Resources/<lang>.lproj/InfoPlist.strings
	for _, dir := range lprojDirs {
		data, err := readFileLimited(filepath.Join(resDir, dir, "InfoPlist.strings"), maxAppMetaFileBytes)
		if err != nil || len(data) == 0 {
			continue
		}
		if name := extractBundleDisplayNameFromStrings(data); name != "" {
			return name
		}
	}

	return ""
}

var bundleDisplayNameKeys = []string{"CFBundleDisplayName", "CFBundleName"}

func extractBundleDisplayNameFromStrings(data []byte) string {
	if bytes.HasPrefix(data, []byte("bplist00")) {
		bp, err := newBplistReader(data)
		if err != nil {
			return ""
		}
		refs := bp.lookupDictRefs(bp.topObject, bundleDisplayNameKeys)
		for _, k := range bundleDisplayNameKeys {
			if ref, ok := refs[k]; ok {
				if s, ok := bp.decodeString(ref); ok {
					if name := cleanAppDisplayName(s); name != "" {
						return name
					}
				}
			}
		}
		return ""
	}
	return pickBundleDisplayName(parseInfoPlistStrings(data))
}

func pickBundleDisplayName(dict map[string]string) string {
	if len(dict) == 0 {
		return ""
	}
	if name := cleanAppDisplayName(dict["CFBundleDisplayName"]); name != "" {
		return name
	}
	if name := cleanAppDisplayName(dict["CFBundleName"]); name != "" {
		return name
	}
	return ""
}

// extractNameFromLoctable lazily looks up only the requested locale(s) and
// CFBundleDisplayName/CFBundleName keys inside a binary InfoPlist.loctable,
// avoiding decoding the ~40+ unused language subtrees.
func extractNameFromLoctable(data []byte, locales []string) string {
	if !bytes.HasPrefix(data, []byte("bplist00")) {
		return ""
	}
	bp, err := newBplistReader(data)
	if err != nil {
		return ""
	}
	locRefs := bp.lookupDictRefs(bp.topObject, locales)
	for _, loc := range locales {
		locRef, ok := locRefs[loc]
		if !ok {
			continue
		}
		nameRefs := bp.lookupDictRefs(locRef, bundleDisplayNameKeys)
		for _, k := range bundleDisplayNameKeys {
			if ref, ok := nameRefs[k]; ok {
				if s, ok := bp.decodeString(ref); ok {
					if name := cleanAppDisplayName(s); name != "" {
						return name
					}
				}
			}
		}
	}
	return ""
}

func parseInfoPlistStrings(data []byte) map[string]string {
	if bytes.HasPrefix(data, []byte("bplist00")) {
		bp, err := newBplistReader(data)
		if err != nil {
			return nil
		}
		return bp.decodeStringDict(bp.topObject)
	}

	trimmed := bytes.TrimSpace(data)
	if bytes.HasPrefix(trimmed, []byte("<?xml")) || bytes.HasPrefix(trimmed, []byte("<plist")) || bytes.HasPrefix(trimmed, []byte("<!DOCTYPE plist")) {
		return parseXMLPlistStringDict(trimmed)
	}

	return parseOpenStepStrings(data)
}

func parseXMLPlistStringDict(data []byte) map[string]string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	out := make(map[string]string)
	depth := 0
	var curKey string
	for {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return out
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "dict":
				depth++
			case "key":
				if depth == 1 {
					var k string
					if err := dec.DecodeElement(&k, &t); err == nil {
						curKey = k
					}
				}
			case "string":
				if depth == 1 && curKey != "" {
					var v string
					if err := dec.DecodeElement(&v, &t); err == nil {
						out[curKey] = v
					}
					curKey = ""
				}
			default:
				if depth == 1 && curKey != "" {
					curKey = ""
				}
			}
		case xml.EndElement:
			if t.Name.Local == "dict" && depth > 0 {
				depth--
			}
		}
	}
	return out
}

// decodeStringsText converts UTF-8 or UTF-16 (BE/LE, with or without BOM) .strings bytes into UTF-8.
func decodeStringsText(data []byte) string {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		return string(data[3:])
	}
	if len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF {
		return decodeUTF16Bytes(data[2:], binary.BigEndian)
	}
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		return decodeUTF16Bytes(data[2:], binary.LittleEndian)
	}
	// Heuristic for BOM-less UTF-16 (common in legacy macOS .strings files).
	if len(data) >= 4 && len(data)%2 == 0 {
		sample := min(len(data), 64)
		evenZeros, oddZeros := 0, 0
		for i := 0; i < sample; i += 2 {
			if data[i] == 0 {
				evenZeros++
			}
			if data[i+1] == 0 {
				oddZeros++
			}
		}
		pairs := sample / 2
		if evenZeros > pairs/3 && oddZeros == 0 {
			return decodeUTF16Bytes(data, binary.BigEndian)
		}
		if oddZeros > pairs/3 && evenZeros == 0 {
			return decodeUTF16Bytes(data, binary.LittleEndian)
		}
	}
	return string(data)
}

func decodeUTF16Bytes(b []byte, order binary.ByteOrder) string {
	n := len(b) / 2
	u16 := make([]uint16, n)
	for i := 0; i < n; i++ {
		u16[i] = order.Uint16(b[i*2 : i*2+2])
	}
	return string(utf16.Decode(u16))
}

// parseOpenStepStrings parses Apple OpenStep .strings key-value pairs,
// handling /* */ & // comments, quoted/unquoted tokens, and \UXXXX escapes.
func parseOpenStepStrings(data []byte) map[string]string {
	s := decodeStringsText(data)
	out := make(map[string]string)
	i := 0
	n := len(s)

	skipWSAndComments := func() {
		for i < n {
			c := s[i]
			if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
				i++
				continue
			}
			if c == '/' && i+1 < n && s[i+1] == '/' {
				i += 2
				for i < n && s[i] != '\n' {
					i++
				}
				continue
			}
			if c == '/' && i+1 < n && s[i+1] == '*' {
				i += 2
				for i+1 < n && !(s[i] == '*' && s[i+1] == '/') {
					i++
				}
				if i+1 < n {
					i += 2
				}
				continue
			}
			break
		}
	}

	readToken := func() (string, bool) {
		skipWSAndComments()
		if i >= n {
			return "", false
		}
		if s[i] == '"' {
			i++
			var b strings.Builder
			for i < n {
				c := s[i]
				if c == '"' {
					i++
					return b.String(), true
				}
				if c == '\\' && i+1 < n {
					i++
					esc := s[i]
					switch esc {
					case 'n':
						b.WriteByte('\n')
						i++
					case 'r':
						b.WriteByte('\r')
						i++
					case 't':
						b.WriteByte('\t')
						i++
					case '"', '\\':
						b.WriteByte(esc)
						i++
					case 'U', 'u':
						if i+5 <= n {
							if v, err := strconv.ParseUint(s[i+1:i+5], 16, 16); err == nil {
								b.WriteRune(rune(v))
								i += 5
								continue
							}
						}
						b.WriteByte(esc)
						i++
					default:
						b.WriteByte(esc)
						i++
					}
					continue
				}
				b.WriteByte(c)
				i++
			}
			return b.String(), true
		}

		start := i
		for i < n {
			c := s[i]
			if c == '=' || c == ';' || c == ' ' || c == '\t' || c == '\r' || c == '\n' {
				break
			}
			i++
		}
		if i == start {
			return "", false
		}
		return s[start:i], true
	}

	for i < n {
		key, ok := readToken()
		if !ok {
			i++
			continue
		}
		skipWSAndComments()
		if i < n && s[i] == '=' {
			i++
			val, ok := readToken()
			if ok {
				out[key] = val
			}
		}
		skipWSAndComments()
		if i < n && s[i] == ';' {
			i++
		}
	}
	return out
}

// bplistReader provides zero-dependency lazy access to Apple bplist00 binary property lists,
// allowing targeted key lookup without recursively decoding unused language subtrees.
type bplistReader struct {
	data              []byte
	offsetIntSize     int
	objectRefSize     int
	numObjects        uint64
	topObject         uint64
	offsetTableOffset uint64
}

func newBplistReader(data []byte) (*bplistReader, error) {
	const trailerSize = 32
	if len(data) < 8+trailerSize || !bytes.HasPrefix(data, []byte("bplist00")) {
		return nil, errors.New("not a bplist00 file")
	}
	trailer := data[len(data)-trailerSize:]
	offsetIntSize := int(trailer[6])
	objectRefSize := int(trailer[7])
	numObjects := binary.BigEndian.Uint64(trailer[8:16])
	topObject := binary.BigEndian.Uint64(trailer[16:24])
	offsetTableOffset := binary.BigEndian.Uint64(trailer[24:32])

	validIntSize := func(sz int) bool {
		return sz == 1 || sz == 2 || sz == 4 || sz == 8
	}
	if !validIntSize(offsetIntSize) || !validIntSize(objectRefSize) {
		return nil, errors.New("invalid bplist int size")
	}
	if numObjects == 0 || numObjects > 1_000_000 || topObject >= numObjects {
		return nil, errors.New("invalid bplist object count")
	}
	bodyEnd := uint64(len(data) - trailerSize)
	if offsetTableOffset < 8 || offsetTableOffset >= bodyEnd {
		return nil, errors.New("invalid bplist offset table")
	}
	if numObjects > (bodyEnd-offsetTableOffset)/uint64(offsetIntSize) {
		return nil, errors.New("bplist offset table out of bounds")
	}
	return &bplistReader{
		data:              data,
		offsetIntSize:     offsetIntSize,
		objectRefSize:     objectRefSize,
		numObjects:        numObjects,
		topObject:         topObject,
		offsetTableOffset: offsetTableOffset,
	}, nil
}

func (r *bplistReader) readBEUint(pos uint64, sz int) (uint64, bool) {
	if pos+uint64(sz) > uint64(len(r.data)) {
		return 0, false
	}
	var v uint64
	for i := 0; i < sz; i++ {
		v = (v << 8) | uint64(r.data[pos+uint64(i)])
	}
	return v, true
}

func (r *bplistReader) objectOffset(idx uint64) (uint64, bool) {
	if idx >= r.numObjects {
		return 0, false
	}
	off, ok := r.readBEUint(r.offsetTableOffset+idx*uint64(r.offsetIntSize), r.offsetIntSize)
	if !ok || off < 8 || off >= r.offsetTableOffset {
		return 0, false
	}
	return off, true
}

func (r *bplistReader) readCount(pos uint64, lo byte) (uint64, uint64, bool) {
	if lo != 0x0F {
		return uint64(lo), pos, true
	}
	if pos >= r.offsetTableOffset {
		return 0, 0, false
	}
	intMarker := r.data[pos]
	if (intMarker >> 4) != 0x1 {
		return 0, 0, false
	}
	sz := 1 << (intMarker & 0x0F)
	if sz <= 0 || sz > 8 {
		return 0, 0, false
	}
	val, ok := r.readBEUint(pos+1, sz)
	if !ok {
		return 0, 0, false
	}
	return val, pos + 1 + uint64(sz), true
}

func (r *bplistReader) decodeString(idx uint64) (string, bool) {
	off, ok := r.objectOffset(idx)
	if !ok {
		return "", false
	}
	marker := r.data[off]
	hi := marker >> 4
	lo := marker & 0x0F
	pos := off + 1
	switch hi {
	case 0x5: // ASCII
		cnt, nextPos, ok := r.readCount(pos, lo)
		if !ok || nextPos+cnt > r.offsetTableOffset {
			return "", false
		}
		return string(r.data[nextPos : nextPos+cnt]), true
	case 0x6: // UTF-16BE
		cnt, nextPos, ok := r.readCount(pos, lo)
		if !ok || cnt > (r.offsetTableOffset-nextPos)/2 {
			return "", false
		}
		return decodeUTF16Bytes(r.data[nextPos:nextPos+cnt*2], binary.BigEndian), true
	default:
		return "", false
	}
}

// lookupDictRefs scans a bplist dictionary and returns value object refs ONLY for keys in wanted.
func (r *bplistReader) lookupDictRefs(dictIdx uint64, wanted []string) map[string]uint64 {
	off, ok := r.objectOffset(dictIdx)
	if !ok {
		return nil
	}
	marker := r.data[off]
	if (marker >> 4) != 0xD {
		return nil
	}
	cnt, nextPos, ok := r.readCount(off+1, marker&0x0F)
	if !ok {
		return nil
	}
	refBytes := uint64(r.objectRefSize)
	if cnt > (r.offsetTableOffset-nextPos)/(2*refBytes) {
		return nil
	}

	wantSet := make(map[string]struct{}, len(wanted))
	for _, w := range wanted {
		wantSet[w] = struct{}{}
	}
	found := make(map[string]uint64, len(wanted))
	valBase := nextPos + cnt*refBytes

	for i := uint64(0); i < cnt; i++ {
		kRef, ok1 := r.readBEUint(nextPos+i*refBytes, r.objectRefSize)
		if !ok1 {
			break
		}
		kStr, ok := r.decodeString(kRef)
		if !ok {
			continue
		}
		if _, match := wantSet[kStr]; !match {
			continue
		}
		if vRef, ok2 := r.readBEUint(valBase+i*refBytes, r.objectRefSize); ok2 {
			found[kStr] = vRef
			if len(found) == len(wantSet) {
				break
			}
		}
	}
	return found
}

func (r *bplistReader) decodeStringDict(dictIdx uint64) map[string]string {
	off, ok := r.objectOffset(dictIdx)
	if !ok {
		return nil
	}
	marker := r.data[off]
	if (marker >> 4) != 0xD {
		return nil
	}
	cnt, nextPos, ok := r.readCount(off+1, marker&0x0F)
	if !ok {
		return nil
	}
	refBytes := uint64(r.objectRefSize)
	if cnt > (r.offsetTableOffset-nextPos)/(2*refBytes) {
		return nil
	}
	out := make(map[string]string, min(int(cnt), 256))
	valBase := nextPos + cnt*refBytes
	for i := uint64(0); i < cnt; i++ {
		kRef, ok1 := r.readBEUint(nextPos+i*refBytes, r.objectRefSize)
		vRef, ok2 := r.readBEUint(valBase+i*refBytes, r.objectRefSize)
		if !ok1 || !ok2 {
			break
		}
		if kStr, ok := r.decodeString(kRef); ok {
			if vStr, ok := r.decodeString(vRef); ok {
				out[kStr] = vStr
			}
		}
	}
	return out
}

// parseDesktopEntryName extracts the localized Name from a Linux XDG .desktop file's [Desktop Entry] section.
func parseDesktopEntryName(data []byte, lang string) string {
	var wantedKeys []string
	if lang == i18n.LangZH {
		wantedKeys = []string{"Name[zh_CN]", "Name[zh-Hans]", "Name[zh]", "Name"}
	} else {
		wantedKeys = []string{"Name[en_US]", "Name[en]", "Name"}
	}

	vals := make(map[string]string, 4)
	inDesktopEntry := false
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			if line == "[Desktop Entry]" {
				inDesktopEntry = true
				continue
			}
			if inDesktopEntry {
				break
			}
			continue
		}
		if !inDesktopEntry {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if strings.HasPrefix(key, "Name") && val != "" {
			vals[key] = val
		}
	}

	for _, k := range wantedKeys {
		if v := strings.TrimSpace(vals[k]); v != "" {
			return v
		}
	}
	return ""
}
