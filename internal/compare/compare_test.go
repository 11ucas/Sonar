package compare

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func strongHash(algo, digest string, size int64, mod time.Time) provider.HashResult {
	return provider.HashResult{
		Algorithm:  algo,
		Digest:     digest,
		Size:       size,
		ModTime:    mod,
		Confidence: provider.HashConfidenceStrong,
		Reason:     "test hash",
	}
}

func TestCompareClassificationTable(t *testing.T) {
	mod := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	digestA := strings.Repeat("a", 64)
	digestB := strings.Repeat("b", 64)
	unsupported := provider.ErrUnsupported

	tests := []struct {
		name           string
		leftNode       fakeNode
		rightNode      fakeNode
		leftHasher     bool
		rightHasher    bool
		leftHash       provider.HashResult
		hasLeftHash    bool
		rightHash      provider.HashResult
		hasRightHash   bool
		leftHashErr    error
		rightHashErr   error
		disableHash    bool
		wantCategory   Category
		wantConfidence provider.HashConfidence
		wantEqual      bool
		wantReason     string
		wantHashCalls  bool
	}{
		{
			name:     "strong digests match",
			leftNode: fileNode(5, mod, ""), rightNode: fileNode(5, mod, ""),
			leftHasher: true, rightHasher: true,
			leftHash: strongHash(provider.HashAlgorithmSHA256, digestA, 5, mod), hasLeftHash: true,
			rightHash: strongHash(provider.HashAlgorithmSHA256, digestA, 5, mod), hasRightHash: true,
			wantCategory: Identical, wantConfidence: provider.HashConfidenceStrong, wantEqual: true,
			wantReason: "match", wantHashCalls: true,
		},
		{
			name:     "strong digests differ",
			leftNode: fileNode(5, mod, ""), rightNode: fileNode(5, mod, ""),
			leftHasher: true, rightHasher: true,
			leftHash: strongHash(provider.HashAlgorithmSHA256, digestA, 5, mod), hasLeftHash: true,
			rightHash: strongHash(provider.HashAlgorithmSHA256, digestB, 5, mod), hasRightHash: true,
			wantCategory: ModifiedStrong, wantConfidence: provider.HashConfidenceStrong, wantEqual: false,
			wantReason: "differ", wantHashCalls: true,
		},
		{
			name:     "weak size and mtime equal",
			leftNode: fileNode(5, mod, ""), rightNode: fileNode(5, mod, ""),
			wantCategory: IdenticalWeak, wantConfidence: provider.HashConfidenceWeak, wantEqual: true,
			wantReason: "does not support content hashing",
		},
		{
			name:     "weak mtime differs",
			leftNode: fileNode(5, mod, ""), rightNode: fileNode(5, mod.Add(time.Second), ""),
			wantCategory: ModifiedWeak, wantConfidence: provider.HashConfidenceWeak, wantEqual: false,
			wantReason: "does not support content hashing",
		},
		{
			name:     "weak size differs",
			leftNode: fileNode(5, mod, ""), rightNode: fileNode(6, mod, ""),
			wantCategory: ModifiedWeak, wantConfidence: provider.HashConfidenceWeak, wantEqual: false,
			wantReason: "does not support content hashing",
		},
		{
			name:     "strong plus weak fallback degrades to weak",
			leftNode: fileNode(5, mod, ""), rightNode: fileNode(5, mod, ""),
			leftHasher: true,
			leftHash:   strongHash(provider.HashAlgorithmSHA256, digestA, 5, mod), hasLeftHash: true,
			wantCategory: IdenticalWeak, wantConfidence: provider.HashConfidenceWeak, wantEqual: true,
			wantReason: "does not support content hashing", wantHashCalls: true,
		},
		{
			name:     "strong plus weak fallback detects size change",
			leftNode: fileNode(5, mod, ""), rightNode: fileNode(6, mod, ""),
			leftHasher: true,
			leftHash:   strongHash(provider.HashAlgorithmSHA256, digestA, 5, mod), hasLeftHash: true,
			wantCategory: ModifiedWeak, wantConfidence: provider.HashConfidenceWeak, wantEqual: false,
			wantReason: "does not support content hashing", wantHashCalls: true,
		},
		{
			name:     "algorithm mismatch degrades to weak",
			leftNode: fileNode(5, mod, ""), rightNode: fileNode(5, mod, ""),
			leftHasher: true, rightHasher: true,
			leftHash: strongHash(provider.HashAlgorithmSHA256, digestA, 5, mod), hasLeftHash: true,
			rightHash: strongHash(provider.HashAlgorithmMD5, strings.Repeat("c", 32), 5, mod), hasRightHash: true,
			wantCategory: IdenticalWeak, wantConfidence: provider.HashConfidenceWeak, wantEqual: true,
			wantReason: "algorithms differ", wantHashCalls: true,
		},
		{
			name:     "provider unsupported fallback",
			leftNode: fileNode(5, mod, ""), rightNode: fileNode(5, mod, ""),
			rightHasher: true, rightHashErr: unsupported,
			wantCategory: IdenticalWeak, wantConfidence: provider.HashConfidenceWeak, wantEqual: true,
			wantReason: "operation not supported", wantHashCalls: true,
		},
		{
			name:     "hash disabled uses weak fallback",
			leftNode: fileNode(5, mod, ""), rightNode: fileNode(5, mod, ""),
			leftHasher: true, rightHasher: true,
			leftHash: strongHash(provider.HashAlgorithmSHA256, digestA, 5, mod), hasLeftHash: true,
			rightHash: strongHash(provider.HashAlgorithmSHA256, digestA, 5, mod), hasRightHash: true,
			disableHash:  true,
			wantCategory: IdenticalWeak, wantConfidence: provider.HashConfidenceWeak, wantEqual: true,
			wantReason: "content hashing disabled",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			leftBase, leftHashes := newFakeTree("left", "/left", map[string]fakeNode{"file.bin": tt.leftNode})
			rightBase, rightHashes := newFakeTree("right", "/right", map[string]fakeNode{"file.bin": tt.rightNode})
			if tt.hasLeftHash {
				leftHashes["/left/file.bin"] = tt.leftHash
			}
			if tt.hasRightHash {
				rightHashes["/right/file.bin"] = tt.rightHash
			}

			var leftP provider.FileProvider = leftBase
			var rightP provider.FileProvider = rightBase
			var leftHashFake, rightHashFake *hashFake
			if tt.leftHasher {
				leftHashFake = newHashFake(leftBase, leftHashes)
				if tt.leftHashErr != nil {
					leftHashFake.hashErrs["/left/file.bin"] = tt.leftHashErr
				}
				leftP = leftHashFake
			}
			if tt.rightHasher {
				rightHashFake = newHashFake(rightBase, rightHashes)
				if tt.rightHashErr != nil {
					rightHashFake.hashErrs["/right/file.bin"] = tt.rightHashErr
				}
				rightP = rightHashFake
			}

			opts := DefaultOptions()
			if tt.disableHash {
				opts.Hash = false
			}
			res, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
				"left": leftP, "right": rightP,
			}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, opts)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Items) != 1 {
				t.Fatalf("items = %+v, want 1", res.Items)
			}
			item := res.Items[0]
			if item.RelPath != "file.bin" || item.Category != tt.wantCategory {
				t.Fatalf("item = %+v, want category %s", item, tt.wantCategory)
			}
			if item.Confidence != tt.wantConfidence {
				t.Fatalf("confidence = %q, want %q", item.Confidence, tt.wantConfidence)
			}
			if !strings.Contains(item.Reason, tt.wantReason) {
				t.Fatalf("reason = %q, want contains %q", item.Reason, tt.wantReason)
			}
			if item.Left == nil || item.Right == nil {
				t.Fatalf("missing entries: %+v", item)
			}
			if item.Left.Size != tt.leftNode.size || item.Right.Size != tt.rightNode.size {
				t.Fatalf("sizes not preserved: left=%+v right=%+v", item.Left, item.Right)
			}
			if !item.Left.ModTime.Equal(tt.leftNode.mod) || !item.Right.ModTime.Equal(tt.rightNode.mod) {
				t.Fatalf("mtimes not preserved: left=%+v right=%+v", item.Left, item.Right)
			}
			if item.LeftHash == nil || item.RightHash == nil || item.Hash == nil {
				t.Fatalf("missing hash details: %+v", item)
			}
			if item.LeftHash.Size != tt.leftNode.size || item.RightHash.Size != tt.rightNode.size {
				t.Fatalf("hash sizes not preserved: left=%+v right=%+v", item.LeftHash, item.RightHash)
			}
			if item.Hash.Equal != tt.wantEqual || item.Hash.Confidence != tt.wantConfidence {
				t.Fatalf("hash comparison = %+v", item.Hash)
			}
			if tt.hasLeftHash && !tt.disableHash && item.LeftHash.Digest != tt.leftHash.Digest {
				t.Fatalf("left digest = %q, want %q", item.LeftHash.Digest, tt.leftHash.Digest)
			}
			if tt.hasRightHash && !tt.disableHash && item.RightHash.Digest != tt.rightHash.Digest {
				t.Fatalf("right digest = %q, want %q", item.RightHash.Digest, tt.rightHash.Digest)
			}
			if tt.wantConfidence == provider.HashConfidenceWeak && item.Hash.Confidence != provider.HashConfidenceWeak {
				t.Fatalf("weak comparison expected, got %+v", item.Hash)
			}
			if tt.disableHash {
				if leftHashFake.hashCalls != 0 || rightHashFake.hashCalls != 0 {
					t.Fatalf("hash calls with disabling: left=%d right=%d", leftHashFake.hashCalls, rightHashFake.hashCalls)
				}
			}
			if tt.wantHashCalls {
				if leftHashFake != nil && tt.hasLeftHash && leftHashFake.hashCalls != 1 {
					t.Fatalf("left hash calls = %d, want 1", leftHashFake.hashCalls)
				}
				if rightHashFake != nil && tt.hasRightHash && rightHashFake.hashCalls != 1 {
					t.Fatalf("right hash calls = %d, want 1", rightHashFake.hashCalls)
				}
			}
		})
	}
}

func TestCompareNestedDirectories(t *testing.T) {
	mod := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	leftNodes := map[string]fakeNode{
		"same.txt":              fileNode(1, mod, "same"),
		"nested/deep/a.txt":     fileNode(2, mod, "a"),
		"left-only-dir/x/y.bin": fileNode(3, mod, "y"),
		"shared/mod.txt":        fileNode(4, mod, "left-mod"),
		"shared/same.txt":       fileNode(5, mod, "shared-same"),
		"empty-both":            dirNode(),
		"empty-left":            dirNode(),
	}
	rightNodes := map[string]fakeNode{
		"same.txt":              fileNode(1, mod, "same"),
		"nested/deep/a.txt":     fileNode(2, mod, "a"),
		"right-only-dir/z.txt":  fileNode(6, mod, "z"),
		"shared/mod.txt":        fileNode(4, mod, "right-mod"),
		"shared/same.txt":       fileNode(5, mod, "shared-same"),
		"empty-both":            dirNode(),
		"empty-right-not-shown": dirNode(),
	}
	leftBase, leftHashes := newFakeTree("left", "/left", leftNodes)
	rightBase, rightHashes := newFakeTree("right", "/right", rightNodes)
	left := newHashFake(leftBase, leftHashes)
	right := newHashFake(rightBase, rightHashes)
	resolver := resolverFor(map[provider.HostID]provider.FileProvider{
		"left": left, "right": right,
	})

	res, err := Compare(context.Background(), resolver,
		Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", res.Errors)
	}
	wantPaths := []string{
		"left-only-dir/x/y.bin",
		"nested/deep/a.txt",
		"right-only-dir/z.txt",
		"same.txt",
		"shared/mod.txt",
		"shared/same.txt",
	}
	if got := itemPaths(res); !reflect.DeepEqual(got, wantPaths) {
		t.Fatalf("paths = %v, want %v", got, wantPaths)
	}
	wantCats := map[string]Category{
		"left-only-dir/x/y.bin": LeftOnly,
		"nested/deep/a.txt":     Identical,
		"right-only-dir/z.txt":  RightOnly,
		"same.txt":              Identical,
		"shared/mod.txt":        ModifiedStrong,
		"shared/same.txt":       Identical,
	}
	for rel, want := range wantCats {
		item := findItem(t, res, rel)
		if item.Category != want {
			t.Fatalf("%s category = %s, want %s", rel, item.Category, want)
		}
	}
	if res.Summary != (Summary{Total: 6, Identical: 3, LeftOnly: 1, RightOnly: 1, ModifiedStrong: 1}) {
		t.Fatalf("summary = %+v", res.Summary)
	}

	// Non-recursive comparison only touches direct children.
	nonRecursive := DefaultOptions()
	nonRecursive.Recursive = false
	res2, err := Compare(context.Background(), resolver,
		Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, nonRecursive)
	if err != nil {
		t.Fatal(err)
	}
	if got := itemPaths(res2); !reflect.DeepEqual(got, []string{"same.txt"}) {
		t.Fatalf("non-recursive paths = %v", got)
	}
}

func TestCompareTypeMismatchAndRoots(t *testing.T) {
	mod := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

	t.Run("nested directory versus file", func(t *testing.T) {
		leftBase, _ := newFakeTree("left", "/left", map[string]fakeNode{
			"ok.txt":          fileNode(5, mod, "ok"),
			"thing/inner.txt": fileNode(1, mod, "inner"),
		})
		rightBase, _ := newFakeTree("right", "/right", map[string]fakeNode{
			"ok.txt": fileNode(5, mod, "ok"),
			"thing":  fileNode(9, mod, ""),
		})
		res, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
			"left": leftBase, "right": rightBase,
		}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
		if err != nil {
			t.Fatal(err)
		}
		if got := itemPaths(res); !reflect.DeepEqual(got, []string{"ok.txt", "thing"}) {
			t.Fatalf("paths = %v", got)
		}
		item := findItem(t, res, "thing")
		if item.Category != TypeMismatch || item.Hash != nil || item.Confidence != "" {
			t.Fatalf("unexpected mismatch item: %+v", item)
		}
		if item.Left == nil || item.Right == nil || !item.Left.IsDir || item.Right.IsDir {
			t.Fatalf("unexpected entries: %+v", item)
		}
		if !strings.Contains(item.Reason, "left is a directory, right is a file") {
			t.Fatalf("reason = %q", item.Reason)
		}
	})

	t.Run("file versus nested directory", func(t *testing.T) {
		leftBase, _ := newFakeTree("left", "/left", map[string]fakeNode{
			"thing": fileNode(9, mod, ""),
		})
		rightBase, _ := newFakeTree("right", "/right", map[string]fakeNode{
			"thing/inner.txt": fileNode(1, mod, "inner"),
		})
		res, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
			"left": leftBase, "right": rightBase,
		}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Items) != 1 {
			t.Fatalf("items = %+v", res.Items)
		}
		item := res.Items[0]
		if item.Category != TypeMismatch || item.RelPath != "thing" ||
			!strings.Contains(item.Reason, "left is a file, right is a directory") {
			t.Fatalf("unexpected item: %+v", item)
		}
	})

	t.Run("root files align by name", func(t *testing.T) {
		leftBase, leftHashes := newSingleFileFake("left", "/left/foo.txt", 5, mod, "same")
		rightBase, rightHashes := newSingleFileFake("right", "/right/bar.bin", 5, mod, "same")
		left := newHashFake(leftBase, leftHashes)
		right := newHashFake(rightBase, rightHashes)
		res, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
			"left": left, "right": right,
		}), Side{HostID: "left", Path: "/left/foo.txt"}, Side{HostID: "right", Path: "/right/bar.bin"}, DefaultOptions())
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Items) != 1 {
			t.Fatalf("items = %+v", res.Items)
		}
		item := res.Items[0]
		if item.RelPath != "foo.txt" || item.Category != Identical || item.Confidence != provider.HashConfidenceStrong {
			t.Fatalf("unexpected root file item: %+v", item)
		}
		if item.Left.Path != "/left/foo.txt" || item.Right.Path != "/right/bar.bin" {
			t.Fatalf("entry paths not preserved: %+v %+v", item.Left, item.Right)
		}
	})

	t.Run("directory root versus file root", func(t *testing.T) {
		leftBase, _ := newFakeTree("left", "/left", map[string]fakeNode{
			"a.txt": fileNode(5, mod, ""),
		})
		rightBase, _ := newSingleFileFake("right", "/right", 5, mod, "")
		res, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
			"left": leftBase, "right": rightBase,
		}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Items) != 1 {
			t.Fatalf("items = %+v", res.Items)
		}
		item := res.Items[0]
		if item.RelPath != "." || item.Category != TypeMismatch {
			t.Fatalf("unexpected item: %+v", item)
		}
		if item.Left == nil || !item.Left.IsDir || item.Right == nil || item.Right.IsDir {
			t.Fatalf("unexpected entries: %+v", item)
		}
	})
}

func TestCompareBaseline(t *testing.T) {
	mod := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	base := strongHash(provider.HashAlgorithmSHA256, "base", 10, mod)
	tests := []struct {
		name         string
		leftPresent  bool
		leftDigest   string
		rightPresent bool
		rightDigest  string
		baselineKey  string
		baseline     *provider.HashResult
		wantCategory Category
		wantConf     provider.HashConfidence
		wantLeftChg  bool
		wantRightChg bool
		wantReason   string
		wantBaseline bool
	}{
		{
			name: "both unchanged", leftPresent: true, leftDigest: "base", rightPresent: true, rightDigest: "base",
			baselineKey: "doc.txt", baseline: &base,
			wantCategory: Identical, wantConf: provider.HashConfidenceStrong, wantBaseline: true,
		},
		{
			name: "left changed only", leftPresent: true, leftDigest: "left-new", rightPresent: true, rightDigest: "base",
			baselineKey: "doc.txt", baseline: &base,
			wantCategory: ModifiedStrong, wantConf: provider.HashConfidenceStrong,
			wantLeftChg: true, wantBaseline: true,
		},
		{
			name: "right changed only", leftPresent: true, leftDigest: "base", rightPresent: true, rightDigest: "right-new",
			baselineKey: "doc.txt", baseline: &base,
			wantCategory: ModifiedStrong, wantConf: provider.HashConfidenceStrong,
			wantRightChg: true, wantBaseline: true,
		},
		{
			name: "both changed differently is conflict", leftPresent: true, leftDigest: "left-new",
			rightPresent: true, rightDigest: "right-new", baselineKey: "doc.txt", baseline: &base,
			wantCategory: Conflict, wantConf: provider.HashConfidenceStrong,
			wantLeftChg: true, wantRightChg: true, wantReason: "both sides changed from baseline", wantBaseline: true,
		},
		{
			name: "both changed identically is not conflict", leftPresent: true, leftDigest: "same-new",
			rightPresent: true, rightDigest: "same-new", baselineKey: "doc.txt", baseline: &base,
			wantCategory: Identical, wantConf: provider.HashConfidenceStrong,
			wantLeftChg: true, wantRightChg: true, wantBaseline: true,
		},
		{
			name: "normalized baseline key", leftPresent: true, leftDigest: "left-new",
			rightPresent: true, rightDigest: "right-new", baselineKey: "./doc.txt", baseline: &base,
			wantCategory: Conflict, wantConf: provider.HashConfidenceStrong,
			wantLeftChg: true, wantRightChg: true, wantReason: "both sides changed from baseline", wantBaseline: true,
		},
		{
			name: "deleted on right and left changed is conflict", leftPresent: true, leftDigest: "left-new",
			rightPresent: false, baselineKey: "doc.txt", baseline: &base,
			wantCategory: Conflict, wantConf: provider.HashConfidenceStrong,
			wantLeftChg: true, wantReason: "right is missing", wantBaseline: true,
		},
		{
			name: "deleted on right and left unchanged is left only", leftPresent: true, leftDigest: "base",
			rightPresent: false, baselineKey: "doc.txt", baseline: &base,
			wantCategory: LeftOnly, wantConf: provider.HashConfidenceStrong, wantBaseline: true,
		},
		{
			name: "baseline absent keeps normal classification", leftPresent: true, leftDigest: "left-new",
			rightPresent: true, rightDigest: "right-new", baselineKey: "other.txt", baseline: &base,
			wantCategory: ModifiedStrong, wantConf: provider.HashConfidenceStrong,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			leftNodes := map[string]fakeNode{}
			rightNodes := map[string]fakeNode{}
			if tt.leftPresent {
				leftNodes["doc.txt"] = fileNode(10, mod, tt.leftDigest)
			}
			if tt.rightPresent {
				rightNodes["doc.txt"] = fileNode(10, mod, tt.rightDigest)
			}
			leftBase, leftHashes := newFakeTree("left", "/left", leftNodes)
			rightBase, rightHashes := newFakeTree("right", "/right", rightNodes)
			left := newHashFake(leftBase, leftHashes)
			right := newHashFake(rightBase, rightHashes)
			opts := DefaultOptions()
			opts.Baseline = map[string]BaselineEntry{
				tt.baselineKey: {Hash: tt.baseline},
			}
			res, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
				"left": left, "right": right,
			}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, opts)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Items) != 1 {
				t.Fatalf("items = %+v", res.Items)
			}
			item := res.Items[0]
			if item.Category != tt.wantCategory || item.Confidence != tt.wantConf {
				t.Fatalf("item = %+v, want %s/%s", item, tt.wantCategory, tt.wantConf)
			}
			if item.LeftChanged != tt.wantLeftChg || item.RightChanged != tt.wantRightChg {
				t.Fatalf("changed flags = left:%v right:%v, want %v/%v",
					item.LeftChanged, item.RightChanged, tt.wantLeftChg, tt.wantRightChg)
			}
			if tt.wantReason != "" && !strings.Contains(item.Reason, tt.wantReason) {
				t.Fatalf("reason = %q, want contains %q", item.Reason, tt.wantReason)
			}
			if (item.Baseline != nil) != tt.wantBaseline {
				t.Fatalf("baseline = %+v, want present=%v", item.Baseline, tt.wantBaseline)
			}
		})
	}
}

func TestCompareBaselineWeakEntry(t *testing.T) {
	mod := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	baseEntry := provider.Entry{Size: 10, ModTime: mod}
	leftBase, _ := newFakeTree("left", "/left", map[string]fakeNode{
		"doc.txt": fileNode(20, mod.Add(time.Second), ""),
	})
	rightBase, _ := newFakeTree("right", "/right", map[string]fakeNode{
		"doc.txt": fileNode(30, mod.Add(2*time.Second), ""),
	})
	opts := DefaultOptions()
	opts.Baseline = map[string]BaselineEntry{
		"doc.txt": {Entry: &baseEntry},
	}
	res, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
		"left": leftBase, "right": rightBase,
	}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("items = %+v", res.Items)
	}
	item := res.Items[0]
	if item.Category != Conflict || item.Confidence != provider.HashConfidenceWeak {
		t.Fatalf("unexpected item: %+v", item)
	}
	if item.Baseline == nil || item.Baseline.Algorithm != provider.HashAlgorithmSizeMtime ||
		!strings.Contains(item.Baseline.Reason, "baseline has no content hash") {
		t.Fatalf("unexpected baseline: %+v", item.Baseline)
	}
	if !item.LeftChanged || !item.RightChanged || !strings.Contains(item.Reason, "both sides changed from baseline") {
		t.Fatalf("unexpected item flags/reason: %+v", item)
	}
}

func TestCompareCancellationAndTimeout(t *testing.T) {
	mod := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

	t.Run("pre-canceled context stops before resolution", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var resolveCalls atomic.Int64
		resolver := ResolverFunc(func(id provider.HostID) (provider.FileProvider, error) {
			resolveCalls.Add(1)
			return nil, errors.New("should not resolve")
		})
		_, err := Compare(ctx, resolver, Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
		if resolveCalls.Load() != 0 {
			t.Fatalf("resolver called %d times after cancellation", resolveCalls.Load())
		}
	})

	t.Run("cancel while listing directory", func(t *testing.T) {
		leftBase, _ := newFakeTree("left", "/left", map[string]fakeNode{
			"a.txt": fileNode(5, mod, ""),
		})
		rightBase, _ := newFakeTree("right", "/right", map[string]fakeNode{
			"a.txt": fileNode(5, mod, ""),
		})
		started := make(chan struct{})
		var once sync.Once
		leftBase.listHook = func(ctx context.Context, dir string) error {
			if dir == "/left" {
				once.Do(func() { close(started) })
				<-ctx.Done()
				return ctx.Err()
			}
			return nil
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := Compare(ctx, resolverFor(map[provider.HostID]provider.FileProvider{
				"left": leftBase, "right": rightBase,
			}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
			done <- err
		}()
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("list hook was not reached")
		}
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected context.Canceled, got %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("Compare did not return after cancellation")
		}
	})

	t.Run("timeout during hashing", func(t *testing.T) {
		leftBase, leftHashes := newFakeTree("left", "/left", map[string]fakeNode{
			"a.txt": fileNode(5, mod, "a"),
		})
		rightBase, rightHashes := newFakeTree("right", "/right", map[string]fakeNode{
			"a.txt": fileNode(5, mod, "a"),
		})
		left := newHashFake(leftBase, leftHashes)
		right := newHashFake(rightBase, rightHashes)
		left.hashDelay = 200 * time.Millisecond
		right.hashDelay = 200 * time.Millisecond
		opts := DefaultOptions()
		opts.Timeout = 20 * time.Millisecond
		start := time.Now()
		_, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
			"left": left, "right": right,
		}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, opts)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected context.DeadlineExceeded, got %v", err)
		}
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("timeout took too long: %v", elapsed)
		}
	})
}

func TestCompareConcurrencyAndLargeTree(t *testing.T) {
	mod := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	nodes := make(map[string]fakeNode)
	const dirs, perDir = 4, 12
	for d := 0; d < dirs; d++ {
		for i := 0; i < perDir; i++ {
			rel := fmt.Sprintf("dir%d/file%02d.bin", d, i)
			nodes[rel] = fileNode(int64(11+i), mod, "digest-"+rel)
		}
	}
	leftBase, leftHashes := newFakeTree("left", "/left", nodes)
	rightBase, rightHashes := newFakeTree("right", "/right", nodes)
	left := newHashFake(leftBase, leftHashes)
	right := newHashFake(rightBase, rightHashes)
	left.hashDelay = 5 * time.Millisecond
	right.hashDelay = 5 * time.Millisecond
	opts := DefaultOptions()
	opts.Concurrency = 3
	res, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
		"left": left, "right": right,
	}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != dirs*perDir {
		t.Fatalf("items = %d, want %d", len(res.Items), dirs*perDir)
	}
	for _, item := range res.Items {
		if item.Category != Identical || item.Confidence != provider.HashConfidenceStrong {
			t.Fatalf("unexpected item: %+v", item)
		}
	}
	leftCalls, leftMax := left.hashStats()
	rightCalls, rightMax := right.hashStats()
	if leftCalls != dirs*perDir || rightCalls != dirs*perDir {
		t.Fatalf("hash calls left=%d right=%d, want %d each", leftCalls, rightCalls, dirs*perDir)
	}
	if leftMax > opts.Concurrency || rightMax > opts.Concurrency {
		t.Fatalf("concurrency exceeded: leftMax=%d rightMax=%d limit=%d", leftMax, rightMax, opts.Concurrency)
	}
	if max(leftMax, rightMax) < 2 {
		t.Fatalf("expected concurrent hashing, got leftMax=%d rightMax=%d", leftMax, rightMax)
	}

	// Concurrency=1 serializes all hash calls.
	left2Base, left2Hashes := newFakeTree("left", "/left", nodes)
	right2Base, right2Hashes := newFakeTree("right", "/right", nodes)
	left2 := newHashFake(left2Base, left2Hashes)
	right2 := newHashFake(right2Base, right2Hashes)
	left2.hashDelay = time.Millisecond
	right2.hashDelay = time.Millisecond
	opts1 := DefaultOptions()
	opts1.Concurrency = 1
	if _, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
		"left": left2, "right": right2,
	}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, opts1); err != nil {
		t.Fatal(err)
	}
	_, lmax := left2.hashStats()
	_, rmax := right2.hashStats()
	if lmax > 1 || rmax > 1 {
		t.Fatalf("concurrency=1 exceeded: leftMax=%d rightMax=%d", lmax, rmax)
	}
}

func TestCompareBatchHasher(t *testing.T) {
	mod := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	nodes := map[string]fakeNode{
		"a.txt":     fileNode(1, mod, "a"),
		"sub/b.txt": fileNode(2, mod, "b"),
		"sub/c.txt": fileNode(3, mod, "c"),
	}
	leftBase, leftHashes := newFakeTree("left", "/left", nodes)
	rightBase, rightHashes := newFakeTree("right", "/right", nodes)
	leftBaseHash := newHashFake(leftBase, leftHashes)
	rightBaseHash := newHashFake(rightBase, rightHashes)
	left := &batchHashFake{hashFake: leftBaseHash}
	right := &batchHashFake{hashFake: rightBaseHash}
	// Missing batch entry falls back to per-file HashFile.
	left.omitPath = "/left/sub/b.txt"
	res, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
		"left": left, "right": right,
	}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 3 {
		t.Fatalf("items = %+v", res.Items)
	}
	for _, item := range res.Items {
		if item.Category != Identical || item.Confidence != provider.HashConfidenceStrong {
			t.Fatalf("unexpected item: %+v", item)
		}
	}
	if left.batchCalls.Load() != 1 || right.batchCalls.Load() != 1 {
		t.Fatalf("batch calls left=%d right=%d, want 1 each", left.batchCalls.Load(), right.batchCalls.Load())
	}
	if leftBaseHash.hashCalls != 1 {
		t.Fatalf("left fallback hash calls = %d, want 1", leftBaseHash.hashCalls)
	}

	t.Run("batch error propagates", func(t *testing.T) {
		leftBase, leftHashes := newFakeTree("left", "/left", map[string]fakeNode{"a.txt": fileNode(1, mod, "a")})
		rightBase, rightHashes := newFakeTree("right", "/right", map[string]fakeNode{"a.txt": fileNode(1, mod, "a")})
		left := &batchHashFake{hashFake: newHashFake(leftBase, leftHashes), batchErr: errors.New("batch failed")}
		right := &batchHashFake{hashFake: newHashFake(rightBase, rightHashes)}
		_, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
			"left": left, "right": right,
		}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
		if err == nil || !strings.Contains(err.Error(), "batch failed") || !strings.Contains(err.Error(), "left") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestCompareErrors(t *testing.T) {
	mod := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

	t.Run("nil resolver", func(t *testing.T) {
		_, err := Compare(context.Background(), nil, Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
		if err == nil || !strings.Contains(err.Error(), "nil resolver") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("resolver error", func(t *testing.T) {
		boom := errors.New("host offline")
		_, err := Compare(context.Background(), ResolverFunc(func(provider.HostID) (provider.FileProvider, error) {
			return nil, boom
		}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
		if !errors.Is(err, boom) || !strings.Contains(err.Error(), "resolve left host") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("nil provider", func(t *testing.T) {
		_, err := Compare(context.Background(), ResolverFunc(func(provider.HostID) (provider.FileProvider, error) {
			return nil, nil
		}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
		if err == nil || !strings.Contains(err.Error(), "nil provider") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("invalid rules fail before resolution", func(t *testing.T) {
		var calls atomic.Int64
		resolver := ResolverFunc(func(provider.HostID) (provider.FileProvider, error) {
			calls.Add(1)
			return nil, errors.New("should not be called")
		})
		opts := DefaultOptions()
		opts.Include = []Rule{{Type: RuleSuffix, Suffix: "tar.gz"}}
		_, err := Compare(context.Background(), resolver, Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, opts)
		var re *RuleError
		if !errors.As(err, &re) || re.Code != "invalid_rule" {
			t.Fatalf("unexpected error: %v", err)
		}
		if calls.Load() != 0 {
			t.Fatalf("resolver called %d times for invalid rules", calls.Load())
		}
	})

	t.Run("root stat error", func(t *testing.T) {
		base, _ := newFakeTree("left", "/left", map[string]fakeNode{})
		statErr := errors.New("permission denied")
		base.statErrs["/left"] = statErr
		other, _ := newFakeTree("right", "/right", map[string]fakeNode{})
		_, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
			"left": base, "right": other,
		}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
		if !errors.Is(err, statErr) || !strings.Contains(err.Error(), "stat left") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("root list error", func(t *testing.T) {
		base, _ := newFakeTree("left", "/left", map[string]fakeNode{"a.txt": fileNode(1, mod, "")})
		listErr := errors.New("readdir failed")
		base.listErrs["/left"] = listErr
		other, _ := newFakeTree("right", "/right", map[string]fakeNode{"a.txt": fileNode(1, mod, "")})
		_, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
			"left": base, "right": other,
		}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
		if !errors.Is(err, listErr) || !strings.Contains(err.Error(), "list left") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("nested list errors are recorded", func(t *testing.T) {
		leftBase, leftHashes := newFakeTree("left", "/left", map[string]fakeNode{
			"ok.txt":         fileNode(10, mod, "ok"),
			"bad/secret.txt": fileNode(1, mod, "secret"),
			"orphan/o.txt":   fileNode(1, mod, "orphan"),
		})
		rightBase, rightHashes := newFakeTree("right", "/right", map[string]fakeNode{
			"ok.txt":        fileNode(10, mod, "ok"),
			"bad/other.txt": fileNode(1, mod, "other"),
		})
		badErr := errors.New("io failure reading bad")
		orphanErr := errors.New("permission denied reading orphan")
		leftBase.listErrs["/left/bad"] = badErr
		leftBase.listErrs["/left/orphan"] = orphanErr
		left := newHashFake(leftBase, leftHashes)
		right := newHashFake(rightBase, rightHashes)
		res, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
			"left": left, "right": right,
		}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
		if err != nil {
			t.Fatalf("nested errors should not abort comparison: %v", err)
		}
		if got := itemPaths(res); !reflect.DeepEqual(got, []string{"ok.txt"}) {
			t.Fatalf("paths = %v, want [ok.txt]", got)
		}
		if len(res.Errors) != 2 {
			t.Fatalf("errors = %+v, want 2", res.Errors)
		}
		byRel := map[string]Issue{}
		for _, issue := range res.Errors {
			byRel[issue.RelPath] = issue
		}
		badIssue, ok := byRel["bad"]
		if !ok || badIssue.Side != "left" || badIssue.Operation != "list" ||
			badIssue.Path != "/left/bad" || !strings.Contains(badIssue.Message, "io failure") {
			t.Fatalf("bad issue = %+v", badIssue)
		}
		orphanIssue, ok := byRel["orphan"]
		if !ok || orphanIssue.Side != "left" || orphanIssue.Operation != "list" ||
			orphanIssue.Path != "/left/orphan" || !strings.Contains(orphanIssue.Message, "permission denied") {
			t.Fatalf("orphan issue = %+v", orphanIssue)
		}
	})

	t.Run("non-context hash error propagates", func(t *testing.T) {
		leftBase, leftHashes := newFakeTree("left", "/left", map[string]fakeNode{"a.txt": fileNode(5, mod, "a")})
		rightBase, rightHashes := newFakeTree("right", "/right", map[string]fakeNode{"a.txt": fileNode(5, mod, "a")})
		left := newHashFake(leftBase, leftHashes)
		right := newHashFake(rightBase, rightHashes)
		hashErr := errors.New("hash transport failed")
		left.hashErrs["/left/a.txt"] = hashErr
		_, err := Compare(context.Background(), resolverFor(map[provider.HostID]provider.FileProvider{
			"left": left, "right": right,
		}), Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
		if !errors.Is(err, hashErr) || !strings.Contains(err.Error(), "hash left") ||
			!strings.Contains(err.Error(), "a.txt") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestResolverAdapters(t *testing.T) {
	mod := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	leftBase, leftHashes := newFakeTree("left", "/left", map[string]fakeNode{"a.txt": fileNode(1, mod, "a")})
	rightBase, rightHashes := newFakeTree("right", "/right", map[string]fakeNode{"a.txt": fileNode(1, mod, "a")})
	left := newHashFake(leftBase, leftHashes)
	right := newHashFake(rightBase, rightHashes)

	reg := provider.NewRegistry()
	reg.Register(left)
	reg.Register(right)
	for name, resolver := range map[string]Resolver{
		"FromRegistry":     FromRegistry(reg),
		"RegistryResolver": RegistryResolver{Registry: reg},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := Compare(context.Background(), resolver,
				Side{HostID: "left", Path: "/left"}, Side{HostID: "right", Path: "/right"}, DefaultOptions())
			if err != nil {
				t.Fatal(err)
			}
			if got := itemPaths(res); !reflect.DeepEqual(got, []string{"a.txt"}) {
				t.Fatalf("paths = %v", got)
			}
			if res.Items[0].Category != Identical {
				t.Fatalf("category = %s", res.Items[0].Category)
			}
		})
	}
	if _, err := FromRegistry(reg).Resolve("missing"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unexpected missing-host error: %v", err)
	}
}
