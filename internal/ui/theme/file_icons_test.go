package theme

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFileIconsAreFullySupported(t *testing.T) {
	icons := map[string]*ui.SVG{
		"folder":  FileFolder,
		"generic": FileGeneric,
		"text":    FileText,
		"pdf":     FilePDF,
		"sheet":   FileSheet,
		"slides":  FileSlides,
		"code":    FileCode,
		"config":  FileConfig,
		"image":   FileImage,
		"video":   FileVideo,
		"audio":   FileAudio,
		"archive": FileArchive,
		"app":     FileApp,
	}
	for name, icon := range icons {
		if missing := icon.Unsupported(); len(missing) > 0 {
			t.Errorf("%s icon uses unsupported SVG features: %v", name, missing)
		}
		if w, h := icon.Size(); w != 128 || h != 128 {
			t.Errorf("%s icon size = %gx%g, want 128x128", name, w, h)
		}
	}
}
