package sonarsync

import (
	"context"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

const targetConnectTimeout = 15 * time.Second

// ensureTargetOnline gives remote providers a chance to restore an on-demand
// connection before the target is reported as unavailable.
func ensureTargetOnline(ctx context.Context, p provider.FileProvider) bool {
	if p == nil {
		return false
	}
	if p.Online() {
		return true
	}
	connectCtx, cancel := context.WithTimeout(ctx, targetConnectTimeout)
	defer cancel()
	return provider.EnsureOnline(connectCtx, p) == nil
}
