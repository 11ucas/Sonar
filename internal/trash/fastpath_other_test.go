//go:build !windows

package trash

import (
	"errors"
	"testing"
)

func TestTrashItemWithFallbackNonWindowsDelegates(t *testing.T) {
	var got string
	calls := 0
	dst, err := TrashItemWithFallback("/tmp/example", func(p string) (string, error) {
		calls++
		got = p
		return "/tmp/trash/example", nil
	})
	if err != nil || dst != "/tmp/trash/example" || calls != 1 || got != "/tmp/example" {
		t.Fatalf("fallback passthrough failed: dst=%q err=%v calls=%d got=%q", dst, err, calls, got)
	}
	wantErr := errors.New("boom")
	if _, err := TrashItemWithFallback("/tmp/x", func(string) (string, error) {
		return "", wantErr
	}); !errors.Is(err, wantErr) {
		t.Fatalf("fallback error = %v, want %v", err, wantErr)
	}
	if _, err := TrashItemWithFallback("/tmp/x", nil); err == nil {
		t.Fatal("expected error for nil fallback")
	}
}
