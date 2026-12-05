package preview

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

func newToolbarTestManager(t *testing.T) (*Manager, Plan) {
	t.Helper()
	tmp := t.TempDir()
	filePath := filepath.Join(tmp, "toolbar.go")
	if err := os.WriteFile(filePath, []byte("package toolbar\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mgr.Close() })
	ent, err := reg.Local().Stat(context.Background(), filePath)
	if err != nil {
		t.Fatal(err)
	}
	plan := mgr.Resolve(ent)
	if plan.Token == "" {
		t.Fatalf("expected a WebView plan with a file token, got %+v", plan)
	}
	return mgr, plan
}

func toolbarTestSpec() ToolbarSpec {
	return ToolbarSpec{
		Primary: []ToolbarItem{
			{ID: "find", Kind: "search", Icon: "search", Tooltip: "Find", Placeholder: "Find"},
			{ID: "wrap", Kind: "toggle", Icon: "wrap", Tooltip: "Wrap"},
		},
		Secondary: []ToolbarItem{
			{
				ID: "view", Kind: "segmented", Icon: "tree", Tooltip: "View", Selected: "tree",
				Items: []ToolbarMenuItem{
					{ID: "tree", Label: "Tree", Icon: "tree"},
					{ID: "raw", Label: "Raw", Icon: "code"},
				},
			},
			{ID: "page", Kind: "stepper", Icon: "outline", Tooltip: "Page", Value: 2, Total: 9, Min: 1, Max: 9},
		},
		Meta: []string{"Go", "UTF-8"},
	}
}

func postToolbarJSON(t *testing.T, mgr *Manager, route, token string, body any) *http.Response {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	url := mgr.BaseURL() + route + "?nonce=" + mgr.sessionNonce
	if token != "" {
		url += "&file=" + token
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func TestToolbarRegisterStateMergeNotifyAndClear(t *testing.T) {
	mgr, plan := newToolbarTestManager(t)
	var notifications int
	unsub := mgr.AddOnToolbarChanged(func(token string) {
		if token == plan.Token {
			notifications++
		}
	})
	defer unsub()

	resp := postToolbarJSON(t, mgr, "/api/toolbar/register", plan.Token, toolbarTestSpec())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("register status = %d", resp.StatusCode)
	}
	got, ok := mgr.Toolbar(plan.Token)
	if !ok || len(got.Primary) != 2 || len(got.Secondary) != 2 || len(got.Meta) != 2 {
		t.Fatalf("unexpected registered toolbar: %+v", got)
	}
	if notifications != 1 {
		t.Fatalf("expected one toolbar notification, got %d", notifications)
	}

	active, disabled, value, total := true, true, 4, 12
	resp = postToolbarJSON(t, mgr, "/api/toolbar/state", plan.Token, ToolbarStatePatch{
		ID:       "wrap",
		Active:   &active,
		Disabled: &disabled,
		Value:    &value,
		Total:    &total,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("state status = %d", resp.StatusCode)
	}
	got, _ = mgr.Toolbar(plan.Token)
	wrap := got.Primary[1]
	if !wrap.Active || !wrap.Disabled || wrap.Value != 4 || wrap.Total != 12 {
		t.Fatalf("state patch was not merged: %+v", wrap)
	}
	resp = postToolbarJSON(t, mgr, "/api/toolbar/state", plan.Token, ToolbarStatePatch{
		ID: "view", Selected: "raw",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("selected state status = %d", resp.StatusCode)
	}
	got, _ = mgr.Toolbar(plan.Token)
	view := got.Secondary[0]
	if view.Selected != "raw" || view.Items[0].Active || !view.Items[1].Active {
		t.Fatalf("selected option merge failed: %+v", view)
	}

	resp = postToolbarJSON(t, mgr, "/api/toolbar/state", plan.Token, map[string]any{"id": "missing"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown state item status = %d, want 400", resp.StatusCode)
	}
	resp = postToolbarJSON(t, mgr, "/api/toolbar/state", "wrong-token", map[string]any{"id": "wrap"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong token status = %d, want 403", resp.StatusCode)
	}

	mgr.ClearToolbar(plan.Token)
	if _, ok := mgr.Toolbar(plan.Token); ok {
		t.Fatal("expected ClearToolbar to remove the registration")
	}
}

func TestToolbarRejectsInvalidAndOversizedSpecs(t *testing.T) {
	mgr, plan := newToolbarTestManager(t)

	cases := []struct {
		name string
		spec ToolbarSpec
	}{
		{
			name: "unknown kind",
			spec: ToolbarSpec{Primary: []ToolbarItem{{ID: "x", Kind: "slider", Tooltip: "X"}}},
		},
		{
			name: "duplicate id",
			spec: ToolbarSpec{Primary: []ToolbarItem{
				{ID: "x", Kind: "button", Tooltip: "X"},
				{ID: "x", Kind: "button", Tooltip: "X"},
			}},
		},
		{
			name: "too many actions",
			spec: func() ToolbarSpec {
				var spec ToolbarSpec
				for i := 0; i <= maxToolbarItems; i++ {
					spec.Primary = append(spec.Primary, ToolbarItem{ID: string(rune('a' + i)), Kind: "button"})
				}
				return spec
			}(),
		},
		{
			name: "tooltip too long",
			spec: ToolbarSpec{Primary: []ToolbarItem{
				{ID: "x", Kind: "button", Tooltip: strings.Repeat("x", maxToolbarTextLen+1)},
			}},
		},
		{
			name: "too many menu options",
			spec: ToolbarSpec{Primary: []ToolbarItem{{
				ID: "menu", Kind: "menu", Tooltip: "Menu",
				Items: make([]ToolbarMenuItem, maxToolbarMenuItems+1),
			}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := mgr.SetToolbar(plan.Token, tc.spec); err == nil {
				t.Fatalf("expected invalid spec to be rejected: %+v", tc.spec)
			}
		})
	}

	resp := postToolbarJSON(t, mgr, "/api/toolbar/register", "", toolbarTestSpec())
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("register without token status = %d, want 403", resp.StatusCode)
	}
	resp = postToolbarJSON(t, mgr, "/api/toolbar/register", "wrong-token", toolbarTestSpec())
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("register with wrong token status = %d, want 403", resp.StatusCode)
	}
	resp = postToolbarJSON(t, mgr, "/api/toolbar/register", plan.Token, map[string]any{
		"primary": []map[string]any{{"id": "x", "kind": "button", "unknown": true}},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown field status = %d, want 400", resp.StatusCode)
	}
}

func TestResolveRejectsLegacyToolbarPlugin(t *testing.T) {
	tmp := t.TempDir()
	pluginsDir := filepath.Join(tmp, "plugins")
	legacyDir := filepath.Join(pluginsDir, "legacy")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
  "id": "legacy.preview",
  "name": "Legacy Preview",
  "version": "0.0.1",
  "entry": "index.html",
  "priority": 999,
  "match": {"extensions": [".legacy-preview"]},
  "capabilities": {"editable": false, "streaming": false},
  "permissions": []
}`
	if err := os.WriteFile(filepath.Join(legacyDir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "index.html"), []byte("<!doctype html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(tmp, "sample.legacy-preview")
	if err := os.WriteFile(filePath, []byte("legacy"), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, pluginsDir, nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	ent, err := reg.Local().Stat(context.Background(), filePath)
	if err != nil {
		t.Fatal(err)
	}
	plan := mgr.Resolve(ent)
	if plan.Kind != KindIncompatible {
		t.Fatalf("expected legacy plugin to be rejected, got %+v", plan)
	}
	if plan.PluginID != "legacy.preview" || plan.PluginName != "Legacy Preview" || plan.PluginPath != legacyDir {
		t.Fatalf("legacy plan did not preserve upgrade details: %+v", plan)
	}
	if plan.Token != "" || plan.URL != "" {
		t.Fatalf("legacy plugin must not receive a preview token or URL: %+v", plan)
	}
}
