package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

const deleteBenchmarkFileCount = 20_011

func makeDeleteBenchmarkTree(b *testing.B) string {
	b.Helper()
	root := filepath.Join(b.TempDir(), "tree")
	if err := os.Mkdir(root, 0o755); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < deleteBenchmarkFileCount; i++ {
		name := fmt.Sprintf("file_%05d.txt", i)
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	return root
}

func makeNestedDeleteBenchmarkTree(b *testing.B) string {
	b.Helper()
	root := filepath.Join(b.TempDir(), "tree")
	if err := os.Mkdir(root, 0o755); err != nil {
		b.Fatal(err)
	}
	for dir := 0; dir < 20; dir++ {
		sub := filepath.Join(root, fmt.Sprintf("dir-%02d", dir))
		if err := os.Mkdir(sub, 0o755); err != nil {
			b.Fatal(err)
		}
		for i := 0; i < 1000; i++ {
			name := fmt.Sprintf("file_%04d.txt", i)
			if err := os.WriteFile(filepath.Join(sub, name), nil, 0o644); err != nil {
				b.Fatal(err)
			}
		}
	}
	for i := 0; i < 11; i++ {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("root_%02d.txt", i)), nil, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	return root
}

func benchmarkDeletePermanent20k(b *testing.B, makeTree func(*testing.B) string, remove func(string) error) {
	b.Helper()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		root := makeTree(b)
		b.StartTimer()
		if err := remove(root); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDeletePermanent20kRemoveAll(b *testing.B) {
	benchmarkDeletePermanent20k(b, makeDeleteBenchmarkTree, os.RemoveAll)
}

func BenchmarkDeletePermanent20kParallel(b *testing.B) {
	p := New(nil)
	ctx := context.Background()
	benchmarkDeletePermanent20k(b, makeDeleteBenchmarkTree, func(path string) error {
		return p.DeletePermanent(ctx, path)
	})
}

func BenchmarkDeletePermanent20kNestedRemoveAll(b *testing.B) {
	benchmarkDeletePermanent20k(b, makeNestedDeleteBenchmarkTree, os.RemoveAll)
}

func BenchmarkDeletePermanent20kNestedParallel(b *testing.B) {
	p := New(nil)
	ctx := context.Background()
	benchmarkDeletePermanent20k(b, makeNestedDeleteBenchmarkTree, func(path string) error {
		return p.DeletePermanent(ctx, path)
	})
}
