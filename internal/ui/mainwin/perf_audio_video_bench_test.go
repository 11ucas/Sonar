package mainwin

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	mygoaudio "github.com/egoist/mygo/audio"
)

func perfWAVBytes(b *testing.B, seconds, rate, channels int) []byte {
	b.Helper()
	samples := make([]float32, rate*channels*seconds)
	for i := range samples {
		samples[i] = float32(i%2000-1000) / 1000
	}
	sound := mygoaudio.NewSound(rate, channels, samples)
	var buf bytes.Buffer
	if err := sound.WriteWAV(&buf); err != nil {
		b.Fatal(err)
	}
	return buf.Bytes()
}

func BenchmarkNativeAudioDecodeWAV10s(b *testing.B) {
	wav := perfWAVBytes(b, 10, 44100, 2)
	_, kind, err := mygoaudio.NewDecoder(bytes.NewReader(wav))
	if err != nil || kind == "" {
		b.Fatalf("decoder: %v kind=%q", err, kind)
	}
	b.SetBytes(int64(len(wav)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dec, _, err := mygoaudio.NewDecoder(bytes.NewReader(wav))
		if err != nil {
			b.Fatal(err)
		}
		buf := make([]float32, 8820)
		for {
			if _, err := dec.Read(buf); err != nil {
				break
			}
		}
	}
}

func BenchmarkNativeAudioRemoteSource4MB(b *testing.B) {
	const size = 4 << 20
	payload := bytes.Repeat([]byte("audio-block-data"), size/16)
	fetch := func(_ context.Context, offset, length int64) ([]byte, int64, error) {
		if offset >= int64(len(payload)) {
			return nil, int64(len(payload)), io.EOF
		}
		end := offset + length
		if end > int64(len(payload)) {
			end = int64(len(payload))
		}
		return payload[offset:end], int64(len(payload)), nil
	}
	ctx := context.Background()
	b.SetBytes(size)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		src := newRemoteAudioSourceWithFetch(ctx, size, 512<<10, 16, fetch)
		if _, err := io.Copy(io.Discard, src); err != nil {
			b.Fatal(err)
		}
		_ = src.Close()
	}
}

func BenchmarkNativeVideoRangeStream8MB(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "video.mp4")
	payload := make([]byte, 8<<20)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		b.Fatal(err)
	}
	p := local.New(nil)
	ctx := context.Background()
	const block = 512 << 10
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for off := int64(0); off < int64(len(payload)); off += block {
			length := int64(block)
			if off+length > int64(len(payload)) {
				length = int64(len(payload)) - off
			}
			rc, _, err := p.OpenRead(ctx, path, provider.ReadRange{Offset: off, Length: length})
			if err != nil {
				b.Fatal(err)
			}
			n, err := io.Copy(io.Discard, rc)
			rc.Close()
			if err != nil || n != length {
				b.Fatal(fmt.Sprintf("n=%d err=%v want=%d", n, err, length))
			}
		}
	}
}
