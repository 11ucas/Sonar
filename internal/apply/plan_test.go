package apply

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

func testEntry(host provider.HostID, p string, size int64, mod time.Time) *provider.Entry {
	return &provider.Entry{
		HostID:  host,
		Path:    p,
		Name:    path.Base(p),
		Ext:     strings.TrimPrefix(path.Ext(p), "."),
		Size:    size,
		ModTime: mod,
		Mode:    0o644,
	}
}

func testHash(digest string, entry *provider.Entry) *provider.HashResult {
	return &provider.HashResult{
		Algorithm:  provider.HashAlgorithmSHA256,
		Digest:     digest,
		Size:       entry.Size,
		ModTime:    entry.ModTime,
		Confidence: provider.HashConfidenceStrong,
		Reason:     "test digest",
	}
}

func testWeakHash(entry *provider.Entry) *provider.HashResult {
	h := provider.WeakHash(*entry, "no content hash")
	return &h
}

func baseResult(items ...compare.Item) *compare.Result {
	return &compare.Result{
		Left:  compare.Side{HostID: "left-host", Path: "/left"},
		Right: compare.Side{HostID: "right-host", Path: "/right"},
		Items: items,
	}
}

func TestBuildPlanDirectionsAndKinds(t *testing.T) {
	mod := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	left := testEntry("left-host", "/left/docs/a.txt", 10, mod)
	right := testEntry("right-host", "/right/docs/a.txt", 12, mod.Add(time.Second))
	rightSame := testEntry("right-host", "/right/docs/a.txt", 10, mod)
	leftHash := testHash("aaaa", left)
	rightHash := testHash("bbbb", right)

	cases := []struct {
		name          string
		dir           Direction
		opts          PlanOptions
		item          compare.Item
		wantKind      ActionKind
		wantSrcHost   provider.HostID
		wantSrcPath   string
		wantTgtHost   provider.HostID
		wantTgtPath   string
		wantWeak      bool
		wantConflict  bool
		wantBlocked   bool
		wantHasSrc    bool
		wantHasTgt    bool
		wantReasonSub string
	}{
		{
			name: "left-only left-to-right copies", dir: LeftToRight,
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.LeftOnly, Confidence: provider.HashConfidenceStrong, Left: left, LeftHash: leftHash},
			wantKind: ActionCopy, wantSrcHost: "left-host", wantSrcPath: "/left/docs/a.txt",
			wantTgtHost: "right-host", wantTgtPath: "/right/docs/a.txt", wantHasSrc: true, wantHasTgt: false,
		},
		{
			name: "right-only left-to-right skips delete by default", dir: LeftToRight,
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.RightOnly, Confidence: provider.HashConfidenceStrong, Right: right, RightHash: rightHash},
			wantKind: ActionSkip, wantSrcHost: "left-host", wantSrcPath: "/left/docs/a.txt",
			wantTgtHost: "right-host", wantTgtPath: "/right/docs/a.txt", wantHasSrc: false, wantHasTgt: true,
			wantReasonSub: "delete disabled",
		},
		{
			name: "right-only left-to-right deletes when enabled", dir: LeftToRight, opts: PlanOptions{DeleteExtras: true},
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.RightOnly, Confidence: provider.HashConfidenceStrong, Right: right, RightHash: rightHash},
			wantKind: ActionDelete, wantSrcHost: "left-host", wantSrcPath: "/left/docs/a.txt",
			wantTgtHost: "right-host", wantTgtPath: "/right/docs/a.txt", wantHasSrc: false, wantHasTgt: true,
		},
		{
			name: "right-only right-to-left copies", dir: RightToLeft,
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.RightOnly, Confidence: provider.HashConfidenceStrong, Right: right, RightHash: rightHash},
			wantKind: ActionCopy, wantSrcHost: "right-host", wantSrcPath: "/right/docs/a.txt",
			wantTgtHost: "left-host", wantTgtPath: "/left/docs/a.txt", wantHasSrc: true, wantHasTgt: false,
		},
		{
			name: "left-only right-to-left skips extra target by default", dir: RightToLeft,
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.LeftOnly, Confidence: provider.HashConfidenceStrong, Left: left, LeftHash: leftHash},
			wantKind: ActionSkip, wantSrcHost: "right-host", wantSrcPath: "/right/docs/a.txt",
			wantTgtHost: "left-host", wantTgtPath: "/left/docs/a.txt", wantHasSrc: false, wantHasTgt: true,
			wantReasonSub: "delete disabled",
		},
		{
			name: "left-only right-to-left deletes extra target when enabled", dir: RightToLeft, opts: PlanOptions{DeleteExtras: true},
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.LeftOnly, Confidence: provider.HashConfidenceStrong, Left: left, LeftHash: leftHash},
			wantKind: ActionDelete, wantSrcHost: "right-host", wantSrcPath: "/right/docs/a.txt",
			wantTgtHost: "left-host", wantTgtPath: "/left/docs/a.txt", wantHasSrc: false, wantHasTgt: true,
		},
		{
			name: "modified strong left-to-right overwrites", dir: LeftToRight,
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.ModifiedStrong, Confidence: provider.HashConfidenceStrong, Left: left, Right: right, LeftHash: leftHash, RightHash: rightHash},
			wantKind: ActionCopy, wantSrcHost: "left-host", wantSrcPath: "/left/docs/a.txt",
			wantTgtHost: "right-host", wantTgtPath: "/right/docs/a.txt", wantHasSrc: true, wantHasTgt: true,
		},
		{
			name: "modified strong right-to-left overwrites", dir: RightToLeft,
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.ModifiedStrong, Confidence: provider.HashConfidenceStrong, Left: left, Right: right, LeftHash: leftHash, RightHash: rightHash},
			wantKind: ActionCopy, wantSrcHost: "right-host", wantSrcPath: "/right/docs/a.txt",
			wantTgtHost: "left-host", wantTgtPath: "/left/docs/a.txt", wantHasSrc: true, wantHasTgt: true,
		},
		{
			name: "identical skips", dir: LeftToRight,
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.Identical, Confidence: provider.HashConfidenceStrong, Left: left, Right: rightSame, LeftHash: leftHash, RightHash: leftHash},
			wantKind: ActionSkip, wantSrcHost: "left-host", wantSrcPath: "/left/docs/a.txt",
			wantTgtHost: "right-host", wantTgtPath: "/right/docs/a.txt", wantHasSrc: true, wantHasTgt: true,
		},
		{
			name: "type mismatch skips and blocks", dir: LeftToRight,
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.TypeMismatch, Left: left, Right: testEntry("right-host", "/right/docs/a.txt", 0, mod)},
			wantKind: ActionSkip, wantSrcHost: "left-host", wantSrcPath: "/left/docs/a.txt",
			wantTgtHost: "right-host", wantTgtPath: "/right/docs/a.txt", wantConflict: true, wantBlocked: true, wantHasSrc: true, wantHasTgt: true,
		},
		{
			name: "conflict blocked by default", dir: LeftToRight,
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.Conflict, Confidence: provider.HashConfidenceStrong, Left: left, Right: right, LeftHash: leftHash, RightHash: rightHash},
			wantKind: ActionCopy, wantSrcHost: "left-host", wantSrcPath: "/left/docs/a.txt",
			wantTgtHost: "right-host", wantTgtPath: "/right/docs/a.txt", wantConflict: true, wantBlocked: true, wantHasSrc: true, wantHasTgt: true,
		},
		{
			name: "conflict allowed explicitly", dir: LeftToRight, opts: PlanOptions{AllowConflicts: true},
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.Conflict, Confidence: provider.HashConfidenceStrong, Left: left, Right: right, LeftHash: leftHash, RightHash: rightHash},
			wantKind: ActionCopy, wantSrcHost: "left-host", wantSrcPath: "/left/docs/a.txt",
			wantTgtHost: "right-host", wantTgtPath: "/right/docs/a.txt", wantConflict: true, wantBlocked: false, wantHasSrc: true, wantHasTgt: true,
		},
		{
			name: "modified weak blocked by default", dir: LeftToRight,
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.ModifiedWeak, Confidence: provider.HashConfidenceWeak, Left: left, Right: right, LeftHash: testWeakHash(left), RightHash: testWeakHash(right)},
			wantKind: ActionCopy, wantSrcHost: "left-host", wantSrcPath: "/left/docs/a.txt",
			wantTgtHost: "right-host", wantTgtPath: "/right/docs/a.txt", wantWeak: true, wantBlocked: true, wantHasSrc: true, wantHasTgt: true,
		},
		{
			name: "modified weak allowed explicitly", dir: LeftToRight, opts: PlanOptions{AllowWeak: true},
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.ModifiedWeak, Confidence: provider.HashConfidenceWeak, Left: left, Right: right, LeftHash: testWeakHash(left), RightHash: testWeakHash(right)},
			wantKind: ActionCopy, wantSrcHost: "left-host", wantSrcPath: "/left/docs/a.txt",
			wantTgtHost: "right-host", wantTgtPath: "/right/docs/a.txt", wantWeak: true, wantBlocked: false, wantHasSrc: true, wantHasTgt: true,
		},
		{
			name: "target-only conflict delete blocked by default", dir: LeftToRight, opts: PlanOptions{DeleteExtras: true},
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.Conflict, Confidence: provider.HashConfidenceStrong, Right: right, RightHash: rightHash},
			wantKind: ActionDelete, wantSrcHost: "left-host", wantSrcPath: "/left/docs/a.txt",
			wantTgtHost: "right-host", wantTgtPath: "/right/docs/a.txt", wantConflict: true, wantBlocked: true, wantHasSrc: false, wantHasTgt: true,
		},
		{
			name: "target-only conflict delete allowed", dir: LeftToRight, opts: PlanOptions{DeleteExtras: true, AllowConflicts: true},
			item:     compare.Item{RelPath: "docs/a.txt", Category: compare.Conflict, Confidence: provider.HashConfidenceStrong, Right: right, RightHash: rightHash},
			wantKind: ActionDelete, wantSrcHost: "left-host", wantSrcPath: "/left/docs/a.txt",
			wantTgtHost: "right-host", wantTgtPath: "/right/docs/a.txt", wantConflict: true, wantBlocked: false, wantHasSrc: false, wantHasTgt: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := BuildPlan(baseResult(tc.item), tc.dir, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if len(plan.Actions) != 1 {
				t.Fatalf("actions = %d, want 1", len(plan.Actions))
			}
			a := plan.Actions[0]
			if a.Kind != tc.wantKind || a.SourceHostID != tc.wantSrcHost || a.SourcePath != tc.wantSrcPath ||
				a.TargetHostID != tc.wantTgtHost || a.TargetPath != tc.wantTgtPath {
				t.Fatalf("action mismatch: got %+v", a)
			}
			if a.Weak != tc.wantWeak || a.Conflict != tc.wantConflict || a.Blocked != tc.wantBlocked {
				t.Fatalf("flags mismatch: weak=%v conflict=%v blocked=%v want %v/%v/%v (%+v)",
					a.Weak, a.Conflict, a.Blocked, tc.wantWeak, tc.wantConflict, tc.wantBlocked, a)
			}
			if (a.Source != nil) != tc.wantHasSrc || (a.Target != nil) != tc.wantHasTgt {
				t.Fatalf("snapshots presence source=%v target=%v want %v/%v", a.Source != nil, a.Target != nil, tc.wantHasSrc, tc.wantHasTgt)
			}
			if tc.wantReasonSub != "" && !strings.Contains(a.Reason, tc.wantReasonSub) {
				t.Fatalf("reason %q does not contain %q", a.Reason, tc.wantReasonSub)
			}
			if tc.wantBlocked && a.BlockReason == "" {
				t.Fatal("blocked action has empty BlockReason")
			}
			if plan.Direction != tc.dir || plan.Left.Path != "/left" || plan.Right.Path != "/right" {
				t.Fatalf("plan metadata mismatch: %+v", plan)
			}
		})
	}
}

func TestBuildPlanSummaryAndValidation(t *testing.T) {
	if _, err := BuildPlan(nil, LeftToRight, PlanOptions{}); err == nil {
		t.Fatal("nil result should fail")
	}
	if _, err := BuildPlan(baseResult(), Direction("sideways"), PlanOptions{}); err == nil {
		t.Fatal("invalid direction should fail")
	}
	mod := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	left := testEntry("left-host", "/left/a.txt", 1, mod)
	right := testEntry("right-host", "/right/b.txt", 2, mod)
	items := []compare.Item{
		{RelPath: "a.txt", Category: compare.LeftOnly, Confidence: provider.HashConfidenceStrong, Left: left, LeftHash: testHash("a", left)},
		{RelPath: "b.txt", Category: compare.Conflict, Confidence: provider.HashConfidenceWeak, Left: left, Right: right, LeftHash: testWeakHash(left), RightHash: testWeakHash(right)},
		{RelPath: "c.txt", Category: compare.Identical, Confidence: provider.HashConfidenceStrong, Left: left, Right: left, LeftHash: testHash("c", left), RightHash: testHash("c", left)},
	}
	plan, err := BuildPlan(baseResult(items...), LeftToRight, PlanOptions{DeleteExtras: true})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary.Total != 3 || plan.Summary.Copy != 2 || plan.Summary.Skip != 1 ||
		plan.Summary.Blocked != 1 || plan.Summary.Weak != 1 || plan.Summary.Conflict != 1 {
		t.Fatalf("summary = %+v", plan.Summary)
	}
	if plan.Actions[0].ID != "a.txt" || plan.Actions[1].ID != "b.txt" {
		t.Fatalf("action IDs = %q %q", plan.Actions[0].ID, plan.Actions[1].ID)
	}
}

func TestCompareAndPlanWithLocalProviders(t *testing.T) {
	leftRoot := t.TempDir()
	rightRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(leftRoot, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(rightRoot, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(leftRoot, "docs", "new.txt"), []byte("new-file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(leftRoot, "docs", "same.txt"), []byte("same"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rightRoot, "docs", "same.txt"), []byte("same"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rightRoot, "docs", "extra.txt"), []byte("extra"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	resolver := compare.FromRegistry(reg)
	left := compare.Side{HostID: provider.LocalHostID, Path: leftRoot}
	right := compare.Side{HostID: provider.LocalHostID, Path: rightRoot}
	plan, res, err := CompareAndPlan(context.Background(), resolver, left, right, LeftToRight, compare.DefaultOptions(), PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.LeftOnly != 1 || res.Summary.Identical != 1 || res.Summary.RightOnly != 1 {
		t.Fatalf("compare summary = %+v", res.Summary)
	}
	byRel := map[string]Action{}
	for _, a := range plan.Actions {
		byRel[a.RelPath] = a
	}
	newAct := byRel["docs/new.txt"]
	if newAct.Kind != ActionCopy || newAct.Blocked || newAct.Weak || newAct.Target != nil ||
		newAct.Source == nil || newAct.Source.Entry == nil || newAct.Source.Hash == nil || !newAct.Source.Hash.Strong() {
		t.Fatalf("new.txt action = %+v", newAct)
	}
	if newAct.TargetPath != filepath.Join(rightRoot, "docs", "new.txt") {
		t.Fatalf("target path = %q", newAct.TargetPath)
	}
	extra := byRel["docs/extra.txt"]
	if extra.Kind != ActionSkip || !strings.Contains(extra.Reason, "delete disabled") {
		t.Fatalf("extra.txt action = %+v", extra)
	}
	same := byRel["docs/same.txt"]
	if same.Kind != ActionSkip || same.Blocked || same.Weak {
		t.Fatalf("same.txt action = %+v", same)
	}
	if plan.Summary.Total != 3 || plan.Summary.Copy != 1 || plan.Summary.Skip != 2 {
		t.Fatalf("plan summary = %+v", plan.Summary)
	}
}
