package pdfnative

import (
	"bytes"
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

func TestZZWASIDirList(t *testing.T) {
	wasm, err := os.ReadFile(filepath.Join("testdata", "zzdir.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	stage, cleanup, err := prepareFontStage(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	shareDir := stage
	ctx := context.Background()
	r := wazero.NewRuntime(ctx)
	defer r.Close(ctx)
	wasi_snapshot_preview1.MustInstantiate(ctx, r)
	var out bytes.Buffer
	cfg := wazero.NewModuleConfig().WithStdout(&out).WithStderr(&out).WithName("zz").
		WithSysWalltime().WithSysNanotime().WithSysNanosleep().WithRandSource(rand.Reader).
		WithFSConfig(wazero.NewFSConfig().WithDirMount(shareDir, "/usr/share"))
	if _, err := r.InstantiateWithConfig(ctx, wasm, cfg); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.Fatalf("WASI readdir output:\n%s", out.String())
	} else {
		t.Logf("WASI readdir output:\n%s", out.String())
	}
}
