//go:build !darwin && !linux && !windows

package trash

import "context"

type emptyBackend struct{}

func (emptyBackend) List(context.Context) ([]Item, error) { return nil, nil }

func newLocalBackend() Backend { return emptyBackend{} }
