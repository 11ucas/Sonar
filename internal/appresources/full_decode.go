package appresources

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Eyevinn/mp4ff/avc"
	"github.com/Eyevinn/mp4ff/bits"
	"github.com/Eyevinn/mp4ff/hevc"
	"github.com/Eyevinn/mp4ff/mp4"
)

var (
	wxgfDecodeLocksMu      sync.Mutex
	wxgfDecodeLocks        = make(map[string]*sync.Mutex)
	quickLookSlots         = make(chan struct{}, 1)
	decodeWXGFFullStreamFn = defaultDecodeWXGFFullStream
)

func wxgfDecodeLockFor(sourcePath string) *sync.Mutex {
	wxgfDecodeLocksMu.Lock()
	defer wxgfDecodeLocksMu.Unlock()
	key := filepath.Clean(sourcePath)
	mu := wxgfDecodeLocks[key]
	if mu == nil {
		mu = &sync.Mutex{}
		wxgfDecodeLocks[key] = mu
	}
	return mu
}

// CachedFullImagePath returns an already decoded full-resolution image cache
// entry for a source .dat file, if present.
func CachedFullImagePath(opts Options, sourcePath string, size int64, mod time.Time) (string, string, bool) {
	if strings.TrimSpace(sourcePath) == "" {
		return "", "", false
	}
	path, _, ext, _, ok := findCachedDecodedWithMode(opts, sourcePath, size, mod, "full")
	if !ok {
		return "", "", false
	}
	return path, ext, true
}

// WXGFFullDecoderAvailable reports whether a full-resolution WXGF decoder can
// be used on this machine (system ffmpeg, or macOS QuickLook).
func WXGFFullDecoderAvailable(opts Options) bool {
	if findFFmpegPath(opts) != "" {
		return true
	}
	return runtime.GOOS == "darwin"
}

// DecodeWXGFFullImage lazily decodes a WXGF-backed .dat file to a full
// resolution PNG/JPEG in the app cache. It is intended to be called only on
// demand (for example when a preview is opened), never during the initial scan.
func DecodeWXGFFullImage(ctx context.Context, opts Options, sourcePath, accountID string, size int64, mod time.Time) (string, string, error) {
	if strings.TrimSpace(sourcePath) == "" {
		return "", "", fmt.Errorf("empty source path")
	}
	lock := wxgfDecodeLockFor(sourcePath)
	lock.Lock()
	defer lock.Unlock()

	if path, ext, ok := CachedFullImagePath(opts, sourcePath, size, mod); ok {
		return path, ext, nil
	}
	data, err := os.ReadFile(sourcePath)
	if err != nil {
		return "", "", err
	}
	dec := newWechatDecryptor(opts)
	payload, format, ok := decryptWeChatDat(data, accountID, dec)
	if !ok || format != "wxgf" {
		return "", "", fmt.Errorf("source is not a decodable WXGF image")
	}
	stream, width, height, err := wxgfHEVCStream(payload)
	if err != nil {
		return "", "", err
	}
	decoded, ext, err := decodeWXGFFullStreamFn(ctx, opts, stream, width, height)
	if err != nil {
		return "", "", err
	}
	if !isViewableImageFormat(ext) || detectPayloadFormat(decoded) == "" {
		return "", "", fmt.Errorf("wxgf decoder returned invalid image data")
	}
	stem := strings.TrimSuffix(filepath.Base(sourcePath), filepath.Ext(sourcePath))
	displayName := stem + "." + ext
	contentPath, err := writeCachedDecoded(opts, sourcePath, displayName, ext, "full", size, mod, decoded)
	if err != nil {
		return "", "", err
	}
	return contentPath, ext, nil
}

func defaultDecodeWXGFFullStream(ctx context.Context, opts Options, stream []byte, width, height int) ([]byte, string, error) {
	if ffmpeg := findFFmpegPath(opts); ffmpeg != "" {
		out, err := decodeHEVCWithFFmpeg(ctx, ffmpeg, stream)
		if err == nil && len(out) > 0 {
			return out, "png", nil
		}
		if runtime.GOOS != "darwin" {
			if err != nil {
				return nil, "", err
			}
			return nil, "", fmt.Errorf("ffmpeg returned no image")
		}
	}
	if runtime.GOOS == "darwin" {
		out, err := decodeHEVCWithQuickLook(ctx, stream, width, height)
		if err != nil {
			return nil, "", err
		}
		return out, "png", nil
	}
	return nil, "", fmt.Errorf("no HEVC decoder available (install ffmpeg or use macOS)")
}

func findFFmpegPath(opts Options) string {
	if configured := strings.TrimSpace(opts.env("FFMPEG_PATH")); configured != "" {
		if info, err := os.Stat(configured); err == nil && !info.IsDir() {
			return configured
		}
		if p, err := exec.LookPath(configured); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}
	return ""
}

func decodeHEVCWithFFmpeg(ctx context.Context, ffmpegPath string, stream []byte) ([]byte, error) {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, ffmpegPath,
		"-hide_banner", "-loglevel", "error",
		"-f", "hevc", "-i", "pipe:0",
		"-frames:v", "1",
		"-f", "image2pipe", "-vcodec", "png",
		"pipe:1")
	cmd.Stdin = bytes.NewReader(stream)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return nil, fmt.Errorf("ffmpeg: %s", msg)
		}
		return nil, err
	}
	if stdout.Len() == 0 {
		return nil, fmt.Errorf("ffmpeg produced no image")
	}
	return stdout.Bytes(), nil
}

func decodeHEVCWithQuickLook(ctx context.Context, stream []byte, width, height int) ([]byte, error) {
	select {
	case quickLookSlots <- struct{}{}:
		defer func() { <-quickLookSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	mp4Data, err := transmuxHEVCToMP4(stream)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "sonar-wxgf-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	mp4Path := filepath.Join(dir, "wxgf.mp4")
	if err := os.WriteFile(mp4Path, mp4Data, 0o600); err != nil {
		return nil, err
	}
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return nil, err
	}
	maxSide := width
	if height > maxSide {
		maxSide = height
	}
	if maxSide <= 0 {
		maxSide = 2048
	}
	if maxSide < 320 {
		maxSide = 320
	}
	if maxSide > 4096 {
		maxSide = 4096
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "/usr/bin/qlmanage", "-t", "-s", fmt.Sprintf("%d", maxSide), "-o", outDir, mp4Path)
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return nil, fmt.Errorf("qlmanage: %s", msg)
		}
		return nil, err
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".png") {
			data, err := os.ReadFile(filepath.Join(outDir, entry.Name()))
			if err != nil {
				return nil, err
			}
			if len(data) > 0 {
				return data, nil
			}
		}
	}
	return nil, fmt.Errorf("qlmanage produced no thumbnail")
}

func wxgfHEVCStream(payload []byte) (stream []byte, width, height int, err error) {
	if len(payload) < 16 || !bytes.HasPrefix(payload, []byte("wxgf")) {
		return nil, 0, 0, fmt.Errorf("invalid wxgf payload")
	}
	headerLen := int(payload[4])
	if headerLen <= 0 || headerLen >= len(payload) {
		return nil, 0, 0, fmt.Errorf("invalid wxgf header")
	}
	patterns := [][]byte{{0x00, 0x00, 0x00, 0x01}, {0x00, 0x00, 0x01}}
	bestOffset, bestSize := -1, 0
	for _, pattern := range patterns {
		offset := 0
		for {
			if headerLen+offset > len(payload) {
				break
			}
			idx := bytes.Index(payload[headerLen+offset:], pattern)
			if idx == -1 {
				break
			}
			abs := headerLen + offset + idx
			if abs >= 4 {
				size := int(payload[abs-4])<<24 | int(payload[abs-3])<<16 | int(payload[abs-2])<<8 | int(payload[abs-1])
				if size > 0 && abs+size <= len(payload) && size > bestSize {
					bestOffset, bestSize = abs, size
				}
			}
			offset += idx + 1
		}
		if bestOffset >= 0 {
			break
		}
	}
	if bestOffset < 0 || bestSize <= 0 {
		return nil, 0, 0, fmt.Errorf("wxgf image stream not found")
	}
	stream = payload[bestOffset : bestOffset+bestSize]
	_, sps, _ := hevc.GetParameterSetsFromByteStream(stream)
	if len(sps) > 0 {
		if parsed, perr := hevc.ParseSPSNALUnit(sps[0]); perr == nil {
			width = int(parsed.PicWidthInLumaSamples)
			height = int(parsed.PicHeightInLumaSamples)
		}
	}
	return stream, width, height, nil
}

func transmuxHEVCToMP4(stream []byte) ([]byte, error) {
	vps, sps, pps := hevc.GetParameterSetsFromByteStream(stream)
	if len(vps) == 0 || len(sps) == 0 || len(pps) == 0 {
		return nil, fmt.Errorf("missing HEVC parameter sets")
	}
	init := mp4.CreateEmptyInit()
	init.AddEmptyTrack(1000, "video", "und")
	if err := init.Moov.Trak.SetHEVCDescriptor("hvc1", vps, sps, pps, nil, true); err != nil {
		return nil, err
	}
	seg := mp4.NewMediaSegment()
	seg.EncOptimize = mp4.OptimizeTrun
	frag, err := mp4.CreateFragment(1, mp4.DefaultTrakID)
	if err != nil {
		return nil, err
	}
	seg.AddFragment(frag)
	sampleData := avc.ConvertByteStreamToNaluSample(stream)
	if len(sampleData) == 0 {
		return nil, fmt.Errorf("empty HEVC sample")
	}
	frag.AddFullSample(mp4.FullSample{
		Sample: mp4.Sample{
			Flags: 0x02000000,
			Dur:   1000,
			Size:  uint32(len(sampleData)),
		},
		DecodeTime: 0,
		Data:       sampleData,
	})
	total := int(init.Size() + seg.Size())
	sw := bits.NewFixedSliceWriter(total)
	if err := init.EncodeSW(sw); err != nil {
		return nil, err
	}
	if err := seg.EncodeSW(sw); err != nil {
		return nil, err
	}
	return sw.Bytes(), nil
}
