package search

import (
	"context"
	"testing"
)

func BenchmarkSearchFuzzy200K(b *testing.B) {
	eng := buildSyntheticEngine(200_000)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = eng.SearchLocalOnly(ctx, "pkg_0123/file", 24)
	}
}
