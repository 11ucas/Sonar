package main

import (
	"os"
	"strings"

	"github.com/11ucas/sonar/internal/pdfnative"
)

// runPDFCacheWarm is a short-lived helper invoked by the desktop UI the first
// time a PDF is previewed. Compiling the embedded PDFium WebAssembly module
// needs ~300 MB of transient Go heap (which macOS does not return promptly);
// doing it in a child process lets the main app load the persisted wazero
// compilation cache in ~150 ms with ~12x fewer allocations.
func runPDFCacheWarm() {
	cacheDir := strings.TrimSpace(os.Getenv("SONAR_PDF_CACHE_DIR"))
	if cacheDir == "" {
		os.Exit(2)
	}
	eng, err := pdfnative.New(pdfnative.Config{CacheDir: cacheDir})
	if err != nil {
		os.Exit(1)
	}
	if err := eng.Close(); err != nil {
		os.Exit(1)
	}
}
