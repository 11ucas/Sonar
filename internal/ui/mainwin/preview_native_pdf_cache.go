package mainwin

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/config"
)

func nativePDFCacheDir() string {
	if dir := config.DataDir(); dir != "" {
		return filepath.Join(dir, "pdfium-cache")
	}
	return ""
}

func nativePDFCacheReady(dir string) bool {
	if dir == "" {
		return false
	}
	ready := false
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			ready = true
			return fs.SkipAll
		}
		return nil
	})
	return ready
}

func isSonarDesktopExecutable(path string) bool {
	switch filepath.Base(path) {
	case "sonar", "sonar.exe":
		return true
	default:
		return false
	}
}

type nativePDFCacheWarmJob struct {
	done chan struct{}
	ok   bool
}

var (
	nativePDFCacheWarmMu   sync.Mutex
	nativePDFCacheWarmJobs = map[string]*nativePDFCacheWarmJob{}
)

// WarmNativePDFCacheInBackground prewarms the wazero compilation cache a short
// time after launch so the first PDF preview loads in ~150 ms instead of
// blocking on a ~2 s WebAssembly compile. The compile runs in a short-lived
// child process, keeping the main process memory footprint unchanged.
func WarmNativePDFCacheInBackground() {
	cacheDir := nativePDFCacheDir()
	if cacheDir == "" || nativePDFCacheReady(cacheDir) {
		return
	}
	go func() {
		time.Sleep(2 * time.Second)
		_ = warmNativePDFCache(cacheDir)
	}()
}

// warmNativePDFCache runs at most one compile child per cache directory. A PDF
// preview opened while the background warm-up is running waits for the same
// child instead of spawning a second compiler.
func warmNativePDFCache(cacheDir string) bool {
	if cacheDir == "" {
		return false
	}
	if nativePDFCacheReady(cacheDir) {
		return true
	}
	nativePDFCacheWarmMu.Lock()
	if job, running := nativePDFCacheWarmJobs[cacheDir]; running {
		nativePDFCacheWarmMu.Unlock()
		<-job.done
		return job.ok
	}
	job := &nativePDFCacheWarmJob{done: make(chan struct{})}
	nativePDFCacheWarmJobs[cacheDir] = job
	nativePDFCacheWarmMu.Unlock()

	ok := warmNativePDFCacheProcess(cacheDir)

	nativePDFCacheWarmMu.Lock()
	job.ok = ok
	delete(nativePDFCacheWarmJobs, cacheDir)
	nativePDFCacheWarmMu.Unlock()
	close(job.done)
	return ok
}

// warmNativePDFCacheProcess compiles the PDFium module in a short-lived child
// process so the main app process never retains the large transient heap peak.
// Returns true when the helper succeeded and populated the cache directory.
func warmNativePDFCacheProcess(cacheDir string) bool {
	if cacheDir == "" {
		return false
	}
	exe, err := os.Executable()
	if err != nil || !isSonarDesktopExecutable(exe) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = append(os.Environ(),
		"SONAR_PDF_CACHE_WARM=1",
		"SONAR_PDF_CACHE_DIR="+cacheDir,
	)
	if err := cmd.Run(); err != nil {
		return false
	}
	return nativePDFCacheReady(cacheDir)
}
