//go:build e2e

package e2e_test

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

var mermaidChunkImport = regexp.MustCompile(`["'](\./chunks/[^"']+\.js)["']`)

// TestE2EMermaidPreviewBundle walks the real Markdown preview entry and the
// lazy-loaded Mermaid bundle, following every relative chunk import so a
// missing or renamed build artifact fails on all three desktop platforms.
func TestE2EMermaidPreviewBundle(t *testing.T) {
	tmp := t.TempDir()
	docPath := filepath.Join(tmp, "diagram.md")
	source := "# Diagram\n\n```mermaid\nflowchart LR\n  A[Start] --> B[End]\n```\n"
	if err := os.WriteFile(docPath, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := preview.NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()

	ent, err := reg.Local().Stat(context.Background(), docPath)
	if err != nil {
		t.Fatal(err)
	}
	plan := mgr.Resolve(ent)
	if plan.Kind != preview.KindWebView || plan.PluginID != "sonar.markdown" || !plan.Editable {
		t.Fatalf("unexpected preview plan: %+v", plan)
	}

	resp, err := http.Get(plan.URL)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(entry), "sonar-mermaid.js") {
		t.Fatalf("markdown entry status=%d does not reference mermaid runtime", resp.StatusCode)
	}

	base := mgr.BaseURL()
	bundleURL := base + "/shared/vendor/wysiwyg/mermaid/sonar-mermaid.js"
	resp, err = http.Get(bundleURL)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("mermaid bundle status=%d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/javascript") {
		t.Fatalf("mermaid bundle content type=%q", ct)
	}
	if !strings.Contains(string(bundle), "window.SonarMermaid") {
		t.Fatal("mermaid bundle does not initialize window.SonarMermaid")
	}

	root, err := url.Parse(bundleURL)
	if err != nil {
		t.Fatal(err)
	}
	root.Path = strings.TrimSuffix(root.Path, "sonar-mermaid.js")

	pending := make(map[string]bool)
	for _, match := range mermaidChunkImport.FindAllSubmatch(bundle, -1) {
		pending[string(match[1])] = true
	}
	if len(pending) == 0 {
		t.Fatal("mermaid bundle did not reference any split chunk")
	}
	seen := make(map[string]bool)
	checked := 0
	for len(pending) > 0 {
		paths := make([]string, 0, len(pending))
		for chunk := range pending {
			paths = append(paths, chunk)
		}
		sort.Strings(paths)
		for _, chunk := range paths {
			if seen[chunk] {
				delete(pending, chunk)
				continue
			}
			seen[chunk] = true
			delete(pending, chunk)
			ref, err := url.Parse(chunk)
			if err != nil {
				t.Fatal(err)
			}
			chunkURL := root.ResolveReference(ref)
			resp, err := http.Get(chunkURL.String())
			if err != nil {
				t.Fatalf("GET %s: %v", chunkURL, err)
			}
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("mermaid chunk %s status=%d", chunk, resp.StatusCode)
			}
			checked++
			for _, match := range mermaidChunkImport.FindAllSubmatch(body, -1) {
				nested := string(match[1])
				if !seen[nested] {
					pending[nested] = true
				}
			}
		}
	}
	if checked < 50 {
		t.Fatalf("expected the Mermaid runtime to reference many chunks, checked %d", checked)
	}
}
