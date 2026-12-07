//go:build !darwin && !windows

package search

func platformSystemIndex() systemIndex { return nil }
