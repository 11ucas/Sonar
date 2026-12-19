package locations

import "testing"

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		in   uint64
		want string
	}{
		{0, "0 B"},
		{1023, "1023 B"},
		{1024, "1.00 KB"},
		{1536, "1.50 KB"},
		{10 * 1024, "10.0 KB"},
		{256 * 1024 * 1024 * 1024, "256 GB"},
		{3 * 1024 * 1024 * 1024 * 1024, "3.00 TB"},
	}
	for _, tc := range tests {
		if got := FormatBytes(tc.in); got != tc.want {
			t.Errorf("FormatBytes(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCapacityMath(t *testing.T) {
	if got := MultiplyBytes(4, 1024); got != 4096 {
		t.Fatalf("MultiplyBytes = %d", got)
	}
	if got := MultiplyBytes(^uint64(0), 2); got != ^uint64(0) {
		t.Fatalf("MultiplyBytes overflow = %d", got)
	}
	if got := ClampFreeBytes(100, 150); got != 100 {
		t.Fatalf("ClampFreeBytes = %d", got)
	}
	if got := UsedBytes(100, 40); got != 60 {
		t.Fatalf("UsedBytes = %d", got)
	}
	item := Item{TotalBytes: 200, FreeBytes: 50}
	if !item.HasCapacity() || item.UsedBytes() != 150 {
		t.Fatalf("unexpected item capacity: has=%v used=%d", item.HasCapacity(), item.UsedBytes())
	}
	if (Item{}).HasCapacity() {
		t.Fatal("zero item should not report capacity")
	}
}
