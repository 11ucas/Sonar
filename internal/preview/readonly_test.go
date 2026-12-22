package preview

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

type readOnlyPreviewProvider struct {
	*local.Provider
	hostID provider.HostID
	prefix string
}

func (p *readOnlyPreviewProvider) HostID() provider.HostID { return p.hostID }

func (p *readOnlyPreviewProvider) IsReadOnlyPath(raw string) bool {
	clean := filepath.Clean(raw)
	prefix := filepath.Clean(p.prefix)
	return clean == prefix || strings.HasPrefix(clean, prefix+string(os.PathSeparator))
}

func TestReadOnlyProviderBlocksTextEditing(t *testing.T) {
	tmp := t.TempDir()
	roDir := filepath.Join(tmp, "ro")
	rwDir := filepath.Join(tmp, "rw")
	if err := os.MkdirAll(roDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(rwDir, 0o755); err != nil {
		t.Fatal(err)
	}
	roPath := filepath.Join(roDir, "readonly.go")
	rwPath := filepath.Join(rwDir, "editable.go")
	if err := os.WriteFile(roPath, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rwPath, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := provider.NewRegistry()
	localProv := local.New(nil)
	ro := &readOnlyPreviewProvider{Provider: localProv, hostID: "phone-ro", prefix: roDir}
	reg.Register(ro)
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mgr.Close() })

	roEnt, err := localProv.Stat(context.Background(), roPath)
	if err != nil {
		t.Fatal(err)
	}
	roEnt.HostID = ro.hostID
	roPlan := mgr.Resolve(roEnt)
	if roPlan.PluginID != "sonar.code" || roPlan.Editable {
		t.Fatalf("read-only plan must be non-editable: %+v", roPlan)
	}
	meta := readTextAPI(t, mgr, roPlan, TextEditMaxBytes)
	if meta["editable"] != false || meta["editBlockReason"] != "readonly" {
		t.Fatalf("unexpected read-only text metadata: %+v", meta)
	}
	mgr.SetEditEnabledForToken(roPlan.Token, true)
	if status, code := saveTextAPI(t, mgr, roPlan, "package main\n// edit\n", 0); status != http.StatusForbidden || code != "readonly" {
		t.Fatalf("read-only save status=%d code=%q, want 403 readonly", status, code)
	}
	got, _ := os.ReadFile(roPath)
	if string(got) != "package main\n" {
		t.Fatalf("read-only file changed: %q", got)
	}

	rwEnt, err := localProv.Stat(context.Background(), rwPath)
	if err != nil {
		t.Fatal(err)
	}
	rwEnt.HostID = ro.hostID
	rwPlan := mgr.Resolve(rwEnt)
	if !rwPlan.Editable {
		t.Fatalf("writable sibling must remain editable: %+v", rwPlan)
	}
	rwMeta := readTextAPI(t, mgr, rwPlan, TextEditMaxBytes)
	if rwMeta["editable"] != true {
		t.Fatalf("writable sibling metadata should be editable: %+v", rwMeta)
	}
}
