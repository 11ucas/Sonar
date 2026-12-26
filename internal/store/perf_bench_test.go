package store

import (
	"context"
	"fmt"
	"testing"
)

func BenchmarkSyncNativeTagsUntagged10k(b *testing.B) {
	st, err := Open(":memory:")
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close()
	records := make([]FileRecord, 10000)
	for i := range records {
		records[i] = FileRecord{
			HostID:          "local",
			Path:            fmt.Sprintf("/tmp/dir/file_%05d.txt", i),
			Name:            fmt.Sprintf("file_%05d.txt", i),
			NativeTagsKnown: true,
		}
	}
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.SyncNativeTags(ctx, "local", records); err != nil {
			b.Fatal(err)
		}
	}
}
