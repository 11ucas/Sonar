package plugins

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"io"
)

// plugins.zip stores all built-in WebView preview plugin bundles and shared
// offline vendor assets compressed (about 1.9 MB instead of ~4.6 MB embedded
// raw). archive/zip.Reader implements fs.FS, so callers keep reading files
// on demand while the release binary stays smaller.
//
//go:embed plugins.zip
var builtinZip []byte

type builtinFS struct {
	*zip.Reader
}

func (f builtinFS) ReadFile(name string) ([]byte, error) {
	file, err := f.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

var BuiltinFS builtinFS

func init() {
	reader, err := zip.NewReader(bytes.NewReader(builtinZip), int64(len(builtinZip)))
	if err != nil {
		panic("plugins: invalid embedded plugins.zip: " + err.Error())
	}
	BuiltinFS = builtinFS{Reader: reader}
}
