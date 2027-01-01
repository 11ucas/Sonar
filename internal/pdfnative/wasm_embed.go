package pdfnative

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"sync"

	"github.com/andybalholm/brotli"
)

// pdfium.wasm.br is the PDFium WebAssembly module from
// github.com/klippa-app/go-pdfium v1.22.0 compressed with Brotli (quality 11).
// Embedding the compressed form and using webassembly.InitWithWASM keeps the
// ~6 MB raw module out of the release binary and saves about 4 MB on disk.
//
//go:embed pdfium.wasm.br
var compressedPDFiumWASM []byte

var (
	pdfiumWASMOnce sync.Once
	pdfiumWASM     []byte
	pdfiumWASMErr  error
)

func bundledPDFiumWASM() ([]byte, error) {
	pdfiumWASMOnce.Do(func() {
		reader := brotli.NewReader(bytes.NewReader(compressedPDFiumWASM))
		const expectedSize = 6000059
		buf := bytes.NewBuffer(make([]byte, 0, expectedSize))
		if _, err := io.Copy(buf, reader); err != nil {
			pdfiumWASMErr = fmt.Errorf("decompress embedded PDFium module: %w", err)
			return
		}
		pdfiumWASM = buf.Bytes()
	})
	return pdfiumWASM, pdfiumWASMErr
}
