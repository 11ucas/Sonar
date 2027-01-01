package compare

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func TestNormalizeRulesTable(t *testing.T) {
	tests := []struct {
		name     string
		in       []Rule
		want     []Rule
		wantCode string
	}{
		{
			name: "glob trims and normalizes slashes",
			in:   []Rule{{Type: " Glob ", Pattern: " dir\\*.log "}},
			want: []Rule{{Type: RuleGlob, Pattern: "dir/*.log"}},
		},
		{
			name: "suffix strips dot and lowercases",
			in:   []Rule{{Type: RuleSuffix, Suffix: ".PDF"}},
			want: []Rule{{Type: RuleSuffix, Suffix: "pdf"}},
		},
		{
			name:     "compound suffix rejected",
			in:       []Rule{{Type: RuleSuffix, Suffix: "tar.gz"}},
			wantCode: "invalid_rule",
		},
		{
			name: "size with KB unit",
			in:   []Rule{{Type: RuleSize, Op: "GE", Value: 1, Unit: "kb"}},
			want: []Rule{{Type: RuleSize, Op: SizeGE, Value: 1, Unit: "KB", Bytes: 1024}},
		},
		{
			name: "size decimal MB",
			in:   []Rule{{Type: RuleSize, Op: "gt", Value: 2.5, Unit: "MB"}},
			want: []Rule{{Type: RuleSize, Op: SizeGT, Value: 2.5, Unit: "MB", Bytes: 2621440}},
		},
		{
			name: "size defaults to MB when unit missing",
			in:   []Rule{{Type: RuleSize, Op: "le", Value: 2}},
			want: []Rule{{Type: RuleSize, Op: SizeLE, Value: 2, Unit: "MB", Bytes: 2097152}},
		},
		{
			name: "size canonicalizes bytes-only form",
			in:   []Rule{{Type: RuleSize, Op: "lt", Bytes: 2048}},
			want: []Rule{{Type: RuleSize, Op: SizeLT, Value: 2, Unit: "KB", Bytes: 2048}},
		},
		{
			name:     "zero size rejected",
			in:       []Rule{{Type: RuleSize, Op: SizeGE, Value: 0, Unit: "MB"}},
			wantCode: "invalid_rule",
		},
		{
			name:     "invalid size op rejected",
			in:       []Rule{{Type: RuleSize, Op: "eq", Value: 1, Unit: "KB"}},
			wantCode: "invalid_rule",
		},
		{
			name:     "invalid size unit rejected",
			in:       []Rule{{Type: RuleSize, Op: SizeGE, Value: 1, Unit: "TB"}},
			wantCode: "invalid_rule",
		},
		{
			name:     "unknown rule type rejected",
			in:       []Rule{{Type: "regex", Pattern: ".*"}},
			wantCode: "invalid_rule",
		},
		{
			name:     "empty glob rejected",
			in:       []Rule{{Type: RuleGlob, Pattern: "   "}},
			wantCode: "invalid_rule",
		},
		{
			name: "duplicate normalized rules rejected",
			in: []Rule{
				{Type: RuleGlob, Pattern: "*.log"},
				{Type: RuleGlob, Pattern: " *.log "},
			},
			wantCode: "duplicate_rule",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeRules(tt.in)
			if tt.wantCode != "" {
				if err == nil {
					t.Fatalf("expected error code %s, got nil (rules=%+v)", tt.wantCode, got)
				}
				var re *RuleError
				if !errors.As(err, &re) || re.Code != tt.wantCode {
					t.Fatalf("error = %v, want code %s", err, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeRules: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("NormalizeRules = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestRulesMatchingTable(t *testing.T) {
	kt := Rule{Type: RuleSize, Op: SizeGT, Value: 1, Unit: "KB"}
	tests := []struct {
		name    string
		include []Rule
		exclude []Rule
		rel     string
		base    string
		size    int64
		want    bool
	}{
		{name: "no rules allow", rel: "deep/a.bin", base: "a.bin", size: 1, want: true},
		{
			name:    "basename glob matches nested file",
			include: []Rule{{Type: RuleGlob, Pattern: "*.txt"}},
			rel:     "deep/dir/notes.txt", base: "notes.txt", size: 10, want: true,
		},
		{
			name:    "basename include excludes non-match",
			include: []Rule{{Type: RuleGlob, Pattern: "*.txt"}},
			rel:     "deep/dir/notes.log", base: "notes.log", size: 10, want: false,
		},
		{
			name:    "slash glob anchors to root",
			include: []Rule{{Type: RuleGlob, Pattern: "src/*.go"}},
			rel:     "other/src/main.go", base: "main.go", size: 10, want: false,
		},
		{
			name:    "slash glob matches anchored path",
			include: []Rule{{Type: RuleGlob, Pattern: "src/*.go"}},
			rel:     "src/main.go", base: "main.go", size: 10, want: true,
		},
		{
			name:    "double star matches nested path",
			include: []Rule{{Type: RuleGlob, Pattern: "docs/**"}},
			rel:     "docs/a/b.md", base: "b.md", size: 10, want: true,
		},
		{
			name:    "question mark does not cross slash",
			include: []Rule{{Type: RuleGlob, Pattern: "a?.txt"}},
			rel:     "dir/ab.txt", base: "ab.txt", size: 10, want: true,
		},
		{
			name:    "suffix matching is case-insensitive",
			include: []Rule{{Type: RuleSuffix, Suffix: ".PDF"}},
			rel:     "reports/Q1.PDF", base: "Q1.PDF", size: 10, want: true,
		},
		{
			name:    "suffix requires dot extension",
			include: []Rule{{Type: RuleSuffix, Suffix: "txt"}},
			rel:     "notes.txt", base: "notes.txt", size: 10, want: true,
		},
		{
			name:    "suffix rejects unrelated extension",
			exclude: []Rule{{Type: RuleSuffix, Suffix: "log"}},
			rel:     "notes.txt", base: "notes.txt", size: 10, want: true,
		},
		{
			name:    "exclude suffix rejects file",
			exclude: []Rule{{Type: RuleSuffix, Suffix: "log"}},
			rel:     "a.log", base: "a.log", size: 10, want: false,
		},
		{
			name:    "exclude glob matches nested basename",
			exclude: []Rule{{Type: RuleGlob, Pattern: "*.tmp"}},
			rel:     "deep/notes.tmp", base: "notes.tmp", size: 10, want: false,
		},
		{
			name:    "exclude glob exact basename checks extension",
			exclude: []Rule{{Type: RuleGlob, Pattern: "*.tmp"}},
			rel:     "deep/notes.tmpx", base: "notes.tmpx", size: 10, want: true,
		},
		{
			name:    "include size ge boundary",
			include: []Rule{{Type: RuleSize, Op: SizeGE, Value: 1, Unit: "KB"}},
			rel:     "a.bin", base: "a.bin", size: 1024, want: true,
		},
		{
			name:    "include size ge below boundary",
			include: []Rule{{Type: RuleSize, Op: SizeGE, Value: 1, Unit: "KB"}},
			rel:     "a.bin", base: "a.bin", size: 1023, want: false,
		},
		{
			name:    "include size gt boundary",
			include: []Rule{kt},
			rel:     "a.bin", base: "a.bin", size: 1024, want: false,
		},
		{
			name:    "include size gt above boundary",
			include: []Rule{kt},
			rel:     "a.bin", base: "a.bin", size: 1025, want: true,
		},
		{
			name:    "include size le boundary",
			include: []Rule{{Type: RuleSize, Op: SizeLE, Value: 1, Unit: "KB"}},
			rel:     "a.bin", base: "a.bin", size: 1024, want: true,
		},
		{
			name:    "include size lt boundary",
			include: []Rule{{Type: RuleSize, Op: SizeLT, Value: 1, Unit: "KB"}},
			rel:     "a.bin", base: "a.bin", size: 1024, want: false,
		},
		{
			name:    "exclude beats include",
			include: []Rule{{Type: RuleGlob, Pattern: "*.txt"}},
			exclude: []Rule{{Type: RuleGlob, Pattern: "secret*.txt"}},
			rel:     "secret-a.txt", base: "secret-a.txt", size: 10, want: false,
		},
		{
			name:    "exclude size applies to file",
			exclude: []Rule{{Type: RuleSize, Op: SizeGE, Value: 1, Unit: "KB"}},
			rel:     "big.bin", base: "big.bin", size: 2048, want: false,
		},
		{
			name:    "exclude size below threshold keeps file",
			exclude: []Rule{{Type: RuleSize, Op: SizeGE, Value: 1, Unit: "KB"}},
			rel:     "small.bin", base: "small.bin", size: 1023, want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules, err := CompileRules(tt.include, tt.exclude)
			if err != nil {
				t.Fatalf("CompileRules: %v", err)
			}
			if got := rules.AllowFile(tt.rel, tt.base, tt.size); got != tt.want {
				t.Fatalf("AllowFile(%q, %q, %d) = %v, want %v", tt.rel, tt.base, tt.size, got, tt.want)
			}
		})
	}
}

func TestRulesSkipDirTable(t *testing.T) {
	build := func(t *testing.T, include, exclude []Rule) *Rules {
		t.Helper()
		r, err := CompileRules(include, exclude)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	tests := []struct {
		name    string
		include []Rule
		exclude []Rule
		rel     string
		base    string
		want    bool
	}{
		{
			name:    "basename glob prunes nested dir",
			exclude: []Rule{{Type: RuleGlob, Pattern: "build"}},
			rel:     "a/b/build", base: "build", want: true,
		},
		{
			name:    "trailing double star prunes directory itself",
			exclude: []Rule{{Type: RuleGlob, Pattern: "vendor/**"}},
			rel:     "vendor", base: "vendor", want: true,
		},
		{
			name:    "include glob never prunes dir",
			include: []Rule{{Type: RuleGlob, Pattern: "*.txt"}},
			rel:     "docs", base: "docs", want: false,
		},
		{
			name:    "suffix exclude does not prune dir",
			exclude: []Rule{{Type: RuleSuffix, Suffix: "log"}},
			rel:     "a.log", base: "a.log", want: false,
		},
		{
			name:    "size exclude does not prune dir",
			exclude: []Rule{{Type: RuleSize, Op: SizeGE, Value: 1, Unit: "KB"}},
			rel:     "large", base: "large", want: false,
		},
		{
			name:    "anchored glob does not prune parent",
			exclude: []Rule{{Type: RuleGlob, Pattern: "src/*.go"}},
			rel:     "src", base: "src", want: false,
		},
		{
			name:    "anchored glob prunes matching nested dir",
			exclude: []Rule{{Type: RuleGlob, Pattern: "src/generated/**"}},
			rel:     "src/generated", base: "generated", want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := build(t, tt.include, tt.exclude)
			if got := rules.SkipDir(tt.rel, tt.base); got != tt.want {
				t.Fatalf("SkipDir(%q, %q) = %v, want %v", tt.rel, tt.base, got, tt.want)
			}
		})
	}
}

func TestCompareFilteringIntegration(t *testing.T) {
	mod := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	nodes := map[string]fakeNode{
		"keep.txt":         fileNode(5, mod, "keep"),
		"data.bin":         fileNode(20, mod, "data"),
		"small.bin":        fileNode(5, mod, "small"),
		"drop.log":         fileNode(50, mod, "drop"),
		"big.tmp":          fileNode(50, mod, "bigtmp"),
		"nested/big.dat":   fileNode(12, mod, "nested"),
		"nested/small.dat": fileNode(1, mod, "nested-small"),
		"build/gen.bin":    fileNode(50, mod, "build"),
		"docs/readme.md":   fileNode(5, mod, "docs"),
		"empty-docs/":      dirNode(),
	}
	leftBase, leftHashes := newFakeTree("left", "/left", nodes)
	rightBase, rightHashes := newFakeTree("right", "/right", nodes)
	left := newHashFake(leftBase, leftHashes)
	right := newHashFake(rightBase, rightHashes)
	opts := DefaultOptions()
	// Include: *.txt OR size >= 10 bytes. Exclude: *.log, *.tmp, build dir.
	opts.Include = []Rule{
		{Type: RuleGlob, Pattern: "*.txt"},
		{Type: RuleSize, Op: SizeGE, Bytes: 10},
	}
	opts.Exclude = []Rule{
		{Type: RuleSuffix, Suffix: "log"},
		{Type: RuleGlob, Pattern: "*.tmp"},
		{Type: RuleGlob, Pattern: "build"},
	}
	res, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
		"left": left, "right": right,
	}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", res.Errors)
	}
	want := []string{"data.bin", "keep.txt", "nested/big.dat"}
	if got := itemPaths(res); !reflect.DeepEqual(got, want) {
		t.Fatalf("items = %v, want %v", got, want)
	}
	// Excluded directory must be pruned before ListDir.
	for _, call := range append(left.listCallPaths(), right.listCallPaths()...) {
		if strings.Contains(call, "build") {
			t.Fatalf("excluded dir was listed: %q", call)
		}
	}
	foundDocsListed := false
	for _, call := range append(left.listCallPaths(), right.listCallPaths()...) {
		if call == "/left/docs" || call == "/right/docs" {
			foundDocsListed = true
		}
	}
	if !foundDocsListed {
		t.Fatal("include rules must not prune directories before matching files")
	}
}
