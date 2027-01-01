//go:build e2e

package e2e_test

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/xuri/excelize/v2"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/docparse"
	"github.com/11ucas/sonar/internal/engine"
	mcpgw "github.com/11ucas/sonar/internal/mcp"
	"github.com/11ucas/sonar/internal/provider"
)

func freeLoopbackPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func standardMCPClient(t *testing.T, endpoint string, httpClient *http.Client) *sdkmcp.ClientSession {
	t.Helper()
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "sonar-e2e", Version: "1.0.0"}, nil)
	session, err := client.Connect(t.Context(), &sdkmcp.StreamableClientTransport{
		Endpoint: endpoint, HTTPClient: httpClient, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect MCP: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func callJSON(t *testing.T, session *sdkmcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if res.IsError {
		t.Fatalf("%s returned tool error: %s", name, toolText(res))
	}
	if len(res.Content) == 0 {
		t.Fatalf("%s returned no content", name)
	}
	text := toolText(res)
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("%s returned non-JSON %q: %v", name, text, err)
	}
	return out
}

func toolText(res *sdkmcp.CallToolResult) string {
	var parts []string
	for _, c := range res.Content {
		if text, ok := c.(*sdkmcp.TextContent); ok {
			parts = append(parts, text.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func requireDenied(t *testing.T, session *sdkmcp.ClientSession, name string, args map[string]any) {
	t.Helper()
	res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s protocol error: %v", name, err)
	}
	if !res.IsError {
		t.Fatalf("%s should have been denied, got %s", name, toolText(res))
	}
	text := strings.ToLower(toolText(res))
	if !strings.Contains(text, "mcp:") && !strings.Contains(text, "policy:") {
		t.Fatalf("%s denial lacks policy reason: %q", name, text)
	}
}

func zlibBytes(t *testing.T, raw string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write([]byte(raw)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeMCPFlatePDF(t *testing.T, path, text string) {
	t.Helper()
	content := zlibBytes(t, "BT\n/F1 18 Tf\n72 720 Td\n("+pdfEscapeE2E(text)+") Tj\nET\n")
	var buf bytes.Buffer
	offsets := map[int]int{}
	writeObj := func(num int, body string) {
		offsets[num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", num, body)
	}
	buf.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, "<< /Type /Pages /Count 1 /Kids [ 3 0 R ] >>")
	writeObj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>")
	writeObj(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	offsets[5] = buf.Len()
	fmt.Fprintf(&buf, "5 0 obj\n<< /Length %d /Filter /FlateDecode >>\nstream\n", len(content))
	buf.Write(content)
	fmt.Fprintf(&buf, "\nendstream\nendobj\n")
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 6\n0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func pdfEscapeE2E(s string) string {
	return strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`).Replace(s)
}

func writeMCPImage(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 90, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func writeMCPDocx(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	defer zw.Close()
	files := map[string]string{
		"word/document.xml": `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
  <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>MCP Wave Two</w:t></w:r></w:p>
  <w:p><w:r><w:t>Guarded document content.</w:t></w:r></w:p>
</w:body></w:document>`,
		"word/styles.xml": `<?xml version="1.0"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
  <w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:pPr><w:outlineLvl w:val="0"/></w:pPr></w:style>
</w:styles>`,
	}
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMCPGatewayEndToEnd(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	allowed := filepath.Join(root, "allowed")
	if err := os.MkdirAll(filepath.Join(allowed, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	txt := filepath.Join(allowed, "notes", "hello.txt")
	if err := os.WriteFile(txt, []byte("line one\nline two\nline three\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	csv := filepath.Join(allowed, "table.csv")
	if err := os.WriteFile(csv, []byte("name,score\nada,10\ngrace,12\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	xlsx := filepath.Join(allowed, "book.xlsx")
	book := excelize.NewFile()
	sheet := book.GetSheetName(0)
	for cell, val := range map[string]any{"A1": "item", "B1": "value", "A2": "alpha", "B2": 42, "A3": "beta", "B3": 7} {
		if err := book.SetCellValue(sheet, cell, val); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.SaveAs(xlsx); err != nil {
		t.Fatal(err)
	}
	_ = book.Close()
	docx := filepath.Join(allowed, "doc.docx")
	writeMCPDocx(t, docx)
	pdf := filepath.Join(allowed, "flate.pdf")
	writeMCPFlatePDF(t, pdf, "compressed pdf payload")
	imgPath := filepath.Join(allowed, "pic.png")
	writeMCPImage(t, imgPath, 900, 600)
	envPath := filepath.Join(allowed, ".env")
	if err := os.WriteFile(envPath, []byte("API_KEY=secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	sshKey := filepath.Join(home, ".ssh", "id_rsa")
	if err := os.WriteFile(sshKey, []byte("private-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(allowed, "escape.txt")
	_ = os.Symlink(sshKey, link)

	cfg := config.Default()
	cfg.Language = "en"
	cfg.IndexRoots = []string{allowed}
	cfg.MCP = config.MCPConfig{
		Enabled: true, Mode: config.MCPModeReadOnly, HTTPEnabled: true,
		HTTPPort: freeLoopbackPort(t),
		Hosts: []config.MCPHostRule{{
			HostID: string(provider.LocalHostID), Permission: config.MCPHostPermRead,
			AllowedRoots: []string{allowed},
		}},
	}
	eng, err := engine.New(cfg, engine.Options{
		DBPath: filepath.Join(root, "index.db"), IdentityDir: filepath.Join(root, "identity"),
		UserPluginsDir:       filepath.Join(root, "plugins"),
		DisablePreviewServer: true, DisableSync: true, DisableTransferRestore: true,
		DisableWatcher: true, DisableConnect: true, DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	defer eng.Close()
	eng.Search.SetPathIndexEnabled(true)
	eng.Search.SetSearchRoots([]string{allowed})

	dataDir := filepath.Join(root, "data")
	gw := mcpgw.NewGateway(eng, mcpgw.GatewayOptions{DataDir: dataDir, HTTPPort: cfg.MCP.HTTPPort})
	if err := gw.Start(); err != nil {
		t.Fatalf("gateway.Start: %v", err)
	}
	defer gw.Stop()
	info, ok := mcpgw.DiscoverGateway(dataDir)
	if !ok {
		raw, _ := os.ReadFile(filepath.Join(dataDir, mcpgw.DiscoveryFileName))
		t.Fatalf("DiscoverGateway failed status=%+v disk=%s", gw.Status(), raw)
	}
	if info.HTTPAddr == "" || info.IPCAddr == "" || len(info.Token) != 64 {
		t.Fatalf("bad discovery info: %+v", info)
	}
	if st, err := os.Stat(filepath.Join(dataDir, mcpgw.DiscoveryFileName)); err != nil {
		t.Fatalf("discovery file missing: %v", err)
	} else if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("discovery permissions err=%v mode=%v", err, st.Mode().Perm())
	}

	httpClient := mcpgw.MCPHTTPClientForDiscovery(info)
	endpoint := "http://unix/mcp"
	switch info.IPCNetwork {
	case mcpgw.IPCNetworkTCP:
		endpoint = "http://" + info.IPCAddr + "/mcp"
	case mcpgw.IPCNetworkPipe:
		endpoint = "http://pipe/mcp"
	}
	session := standardMCPClient(t, endpoint, httpClient)

	tools, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 6 {
		t.Fatalf("tools = %d, want 6: %+v", len(tools.Tools), tools.Tools)
	}
	for _, tool := range tools.Tools {
		if tool.Annotations == nil {
			t.Fatalf("tool %s lacks annotations", tool.Name)
		}
		if tool.Name != "sonar_space_stage" && !tool.Annotations.ReadOnlyHint {
			t.Fatalf("read tool %s is not marked read-only", tool.Name)
		}
	}
	resources, err := session.ListResources(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(resources.Resources) != 2 {
		t.Fatalf("resources = %d, want 2", len(resources.Resources))
	}
	templates, err := session.ListResourceTemplates(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(templates.ResourceTemplates) != 2 {
		t.Fatalf("templates = %d, want 2", len(templates.ResourceTemplates))
	}

	hosts := callJSON(t, session, "sonar_list_hosts", map[string]any{})
	if got := hosts["hosts"].([]any); len(got) != 1 {
		t.Fatalf("hosts = %+v", hosts)
	}
	listed := callJSON(t, session, "sonar_list_dir", map[string]any{
		"host_id": "local", "path": allowed, "sort_by": "name",
	})
	entryList := listed["entries"].([]any)
	if len(entryList) < 6 {
		t.Fatalf("entries = %+v", listed)
	}
	seenNames := map[string]bool{}
	for _, raw := range entryList {
		entry := raw.(map[string]any)
		seenNames[entry["name"].(string)] = true
		if !isUnderRoot(entry["path"].(string), allowed) {
			t.Fatalf("listed entry escaped root: %+v", entry)
		}
	}
	for _, name := range []string{"table.csv", "book.xlsx", "doc.docx", "flate.pdf", "pic.png", "notes"} {
		if !seenNames[name] {
			t.Fatalf("missing %q from list: %+v", name, seenNames)
		}
	}

	st := callJSON(t, session, "sonar_stat", map[string]any{"host_id": "local", "path": txt})
	if st["name"] != "hello.txt" || st["is_dir"] != false {
		t.Fatalf("stat = %+v", st)
	}

	search := callJSON(t, session, "sonar_search", map[string]any{
		"host_id": "local", "directory": allowed, "query": "hello", "mode": "all", "limit": 5,
	})
	if len(search["hits"].([]any)) == 0 {
		t.Fatalf("search found nothing: %+v", search)
	}

	text := callJSON(t, session, "sonar_read_file", map[string]any{
		"host_id": "local", "path": txt, "start_line": 2, "max_lines": 1,
	})
	if text["text"] != "line two" || text["metadata"].(map[string]any)["untrusted_content"] != true {
		t.Fatalf("text read = %+v", text)
	}
	for name, p := range map[string]string{"csv": csv, "xlsx": xlsx, "docx": docx, "pdf": pdf} {
		out := callJSON(t, session, "sonar_read_file", map[string]any{"host_id": "local", "path": p})
		if txt, _ := out["text"].(string); !strings.Contains(strings.ToLower(txt), nameKeyword(name)) {
			t.Fatalf("%s read missing %q: %+v", name, nameKeyword(name), out)
		}
	}

	t.Run("archive and pagination", func(t *testing.T) {
		archivePath := filepath.Join(allowed, "pkg.zip")
		var zbuf bytes.Buffer
		zw := zip.NewWriter(&zbuf)
		for name, body := range map[string]string{
			"sub/inside.txt": "archive inner text",
			"top.txt":        "top level text",
		} {
			w, err := zw.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte(body)); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(archivePath, zbuf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}

		listing := callJSON(t, session, "sonar_list_dir", map[string]any{
			"host_id": "local", "path": archivePath + "!/sub", "sort_by": "name",
		})
		entries := listing["entries"].([]any)
		if len(entries) != 1 {
			t.Fatalf("archive listing = %+v", listing)
		}
		if name := entries[0].(map[string]any)["name"]; name != "inside.txt" {
			t.Fatalf("archive entry name = %v", name)
		}
		inner := callJSON(t, session, "sonar_read_file", map[string]any{
			"host_id": "local", "path": archivePath + "!/sub/inside.txt",
		})
		if inner["text"] != "archive inner text" {
			t.Fatalf("archive read = %+v", inner)
		}

		first := callJSON(t, session, "sonar_list_dir", map[string]any{
			"host_id": "local", "path": allowed, "sort_by": "name", "limit": 2,
		})
		cursor, _ := first["next_cursor"].(string)
		if cursor == "" || len(first["entries"].([]any)) != 2 {
			t.Fatalf("first page = %+v", first)
		}
		second := callJSON(t, session, "sonar_list_dir", map[string]any{
			"host_id": "local", "path": allowed, "sort_by": "name", "limit": 2, "cursor": cursor,
		})
		secondEntries := second["entries"].([]any)
		if len(secondEntries) == 0 {
			t.Fatalf("second page = %+v", second)
		}
		for _, raw := range secondEntries {
			entry := raw.(map[string]any)
			for _, prior := range first["entries"].([]any) {
				if prior.(map[string]any)["path"] == entry["path"] {
					t.Fatalf("cursor repeated %v", entry["path"])
				}
			}
		}
	})

	imageRes, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name: "sonar_read_file", Arguments: map[string]any{"host_id": "local", "path": imgPath},
	})
	if err != nil {
		t.Fatal(err)
	}
	if imageRes.IsError {
		t.Fatalf("image read failed: %s", toolText(imageRes))
	}
	var imageBytes int
	for _, c := range imageRes.Content {
		if img, ok := c.(*sdkmcp.ImageContent); ok {
			if img.MIMEType != "image/jpeg" {
				t.Fatalf("image mime = %q", img.MIMEType)
			}
			imageBytes += len(img.Data)
			if len(img.Data) > 300*1024 {
				t.Fatalf("image payload %d exceeds MCP low-detail budget", len(img.Data))
			}
		}
	}
	if imageBytes == 0 {
		t.Fatalf("image read returned no ImageContent: %+v", imageRes.Content)
	}

	stage := callJSON(t, session, "sonar_space_stage", map[string]any{
		"action": "add", "refs": []map[string]any{{"host_id": "local", "path": txt}},
	})
	added := stage["added"].([]any)
	if len(added) != 1 {
		t.Fatalf("stage add = %+v", stage)
	}
	staged := callJSON(t, session, "sonar_space_stage", map[string]any{"action": "list"})
	if len(staged["items"].([]any)) != 1 {
		t.Fatalf("stage list = %+v", staged)
	}
	items, err := eng.Space.List(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("space service list = %+v, %v", items, err)
	}
	id := added[0].(map[string]any)["id"].(string)
	removed := callJSON(t, session, "sonar_space_stage", map[string]any{"action": "remove", "ids": []string{id}})
	if len(removed["removed"].([]any)) != 1 {
		t.Fatalf("stage remove = %+v", removed)
	}
	items, _ = eng.Space.List(ctx)
	if len(items) != 0 {
		t.Fatalf("space not empty after remove: %+v", items)
	}

	requireDenied(t, session, "sonar_read_file", map[string]any{"host_id": "local", "path": envPath})
	requireDenied(t, session, "sonar_read_file", map[string]any{"host_id": "local", "path": link})
	audits, err := eng.Store.ListMCPAuditLogs(ctx, 50)
	if err != nil {
		t.Fatal(err)
	}
	denied := 0
	risks := map[string]string{}
	for _, rec := range audits {
		if rec.Decision == "denied" {
			denied++
		}
		risks[rec.ToolName] = rec.RiskLevel
		if rec.DurationMs < 0 {
			t.Fatalf("audit %s has negative duration: %+v", rec.ToolName, rec)
		}
	}
	if denied < 2 {
		t.Fatalf("audit denied count = %d, records=%+v", denied, audits)
	}
	if risks["sonar_read_file"] != "L0" || risks["sonar_space_stage"] != "L1" {
		t.Fatalf("audit risk levels = %+v", risks)
	}

	assertHTTPDenied(t, info, "https://evil.example", "GET", "Origin")
	assertHTTPDenied(t, info, "evil.example:"+portOf(info.HTTPAddr), "GET", "Host")
	assertHTTPUnauthorized(t, info, "")
	assertHTTPUnauthorized(t, info, "Bearer not-the-real-token")

	t.Run("stdio bridge", func(t *testing.T) {
		inR, inW := io.Pipe()
		var out bytes.Buffer
		var outMu sync.Mutex
		bridgeOut := writerFunc(func(p []byte) (int, error) {
			outMu.Lock()
			defer outMu.Unlock()
			return out.Write(p)
		})
		errCh := make(chan error, 1)
		go func() {
			errCh <- mcpgw.RunBridge(t.Context(), inR, bridgeOut, mcpgw.BridgeOptions{Info: info, ClientName: "bridge-e2e"})
		}()
		frames := []string{
			`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"bridge-e2e","version":"1"}}}`,
			`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
			`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
			`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"sonar_list_hosts","arguments":{}}}`,
		}
		for _, frame := range frames {
			if _, err := io.WriteString(inW, frame+"\n"); err != nil {
				t.Fatal(err)
			}
		}
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			outMu.Lock()
			got := out.String()
			outMu.Unlock()
			if strings.Contains(got, `"id":3`) && strings.Contains(got, "sonar_list_hosts") {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		_ = inW.Close()
		select {
		case err := <-errCh:
			if err != nil && !errors.Is(err, io.ErrClosedPipe) {
				t.Fatalf("bridge: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("bridge did not exit")
		}
		outMu.Lock()
		raw := out.String()
		outMu.Unlock()
		for _, want := range []string{"sonar", `"tools"`, `\"hosts\"`, `"id":3`} {
			if !strings.Contains(raw, want) {
				t.Fatalf("bridge output missing %q:\n%s", want, raw)
			}
		}
	})

	t.Run("resources", func(t *testing.T) {
		for _, uri := range []string{"sonar://hosts", "sonar://space"} {
			res, err := session.ReadResource(t.Context(), &sdkmcp.ReadResourceParams{URI: uri})
			if err != nil || len(res.Contents) == 0 || res.Contents[0].Text == "" {
				t.Fatalf("read %s = %+v, %v", uri, res, err)
			}
		}
	})

	t.Run("pdf docparse fixture still works", func(t *testing.T) {
		reader := docparse.NewReader(eng.Registry, nil, eng.AppResourcesOptions())
		defer reader.Close()
		res, err := reader.Read(ctx, provider.LocalHostID, pdf, docparse.ReadOptions{})
		if err != nil || !strings.Contains(res.Text, "compressed pdf payload") {
			t.Fatalf("direct PDF read = %+v, %v", res, err)
		}
	})

	_ = gw.ApplyConfig(cfg.MCP)
	if st := gw.Status(); !st.Running || st.HTTPAddr == "" || st.IPCAddr == "" {
		t.Fatalf("status after reload = %+v", st)
	}
}

func nameKeyword(name string) string {
	switch name {
	case "csv":
		return "grace"
	case "xlsx":
		return "alpha"
	case "docx":
		return "guarded document"
	case "pdf":
		return "compressed pdf payload"
	default:
		return name
	}
}

func portOf(addr string) string {
	if i := strings.LastIndexByte(addr, ':'); i >= 0 {
		return addr[i+1:]
	}
	return ""
}

func isUnderRoot(candidate, root string) bool {
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		resolvedRoot = root
	}
	resolvedCandidate, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		resolvedCandidate = candidate
	}
	rel, err := filepath.Rel(filepath.Clean(resolvedRoot), filepath.Clean(resolvedCandidate))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)))
}

func assertHTTPDenied(t *testing.T, info mcpgw.DiscoveryInfo, host, method, attack string) {
	t.Helper()
	url := "http://" + info.HTTPAddr + "/mcp"
	req, err := http.NewRequest(method, url, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = host
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+info.Token)
	if attack == "Origin" {
		req.Host = info.HTTPAddr
		req.Header.Set("Origin", host)
	}
	res, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("HTTP attack %s: %v", attack, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("%s attack = %d, want 403", attack, res.StatusCode)
	}
}

// assertHTTPUnauthorized verifies the loopback HTTP transport rejects a request
// without a valid bearer token. An empty authorizationHeader omits the header
// entirely to cover the missing-token path.
func assertHTTPUnauthorized(t *testing.T, info mcpgw.DiscoveryInfo, authorizationHeader string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, "http://"+info.HTTPAddr+"/mcp", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if authorizationHeader != "" {
		req.Header.Set("Authorization", authorizationHeader)
	}
	res, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("HTTP authorization probe: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("authorization %q = %d, want 401", authorizationHeader, res.StatusCode)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }
