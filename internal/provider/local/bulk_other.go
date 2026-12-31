//go:build !darwin && !windows && !linux

package local

import (
	"context"

	"github.com/11ucas/sonar/internal/provider"
)

func (p *Provider) listDirFast(context.Context, string) ([]provider.Entry, bool) {
	return nil, false
}
