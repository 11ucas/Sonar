package transfer

import (
	"context"
	"io"
	"sync"
	"time"
)

const throttledReadChunkSize = 32 * 1024

// bandwidthLimiter is a cancellable token-bucket limiter shared by one or more
// transfer readers. rate is in bytes per second; rate <= 0 means unlimited.
type bandwidthLimiter struct {
	mu     sync.Mutex
	rate   float64
	tokens float64
	burst  float64
	last   time.Time
}

func newBandwidthLimiter(bytesPerSec int64) *bandwidthLimiter {
	if bytesPerSec <= 0 {
		return &bandwidthLimiter{}
	}
	rate := float64(bytesPerSec)
	return &bandwidthLimiter{
		rate:  rate,
		burst: rate, // allow at most one second of accumulated credit
	}
}

func (l *bandwidthLimiter) RateBytesPerSec() int64 {
	if l == nil {
		return 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return int64(l.rate)
}

func (l *bandwidthLimiter) Active() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.rate > 0
}

// WaitN accounts for n bytes against the bucket and sleeps (cancellably) until
// the reservation is paid off. Concurrent callers serialize through shared
// token debt so a global limiter caps aggregate throughput across tasks/workers.
func (l *bandwidthLimiter) WaitN(ctx context.Context, n int) error {
	if l == nil || n <= 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	l.mu.Lock()
	if l.rate <= 0 {
		l.mu.Unlock()
		return nil
	}
	now := time.Now()
	if !l.last.IsZero() {
		l.tokens += now.Sub(l.last).Seconds() * l.rate
		if l.tokens > l.burst {
			l.tokens = l.burst
		}
	}
	l.last = now
	l.tokens -= float64(n)
	wait := time.Duration(0)
	if l.tokens < 0 {
		wait = time.Duration(-l.tokens / l.rate * float64(time.Second))
	}
	l.mu.Unlock()

	if wait <= 0 {
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		// Refund this reservation so cancellation/pause does not penalize the
		// next transfer sharing the limiter.
		l.mu.Lock()
		l.tokens += float64(n)
		if l.tokens > l.burst {
			l.tokens = l.burst
		}
		l.mu.Unlock()
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// throttledReader waits on the limiter after reading bytes and caps individual
// Read calls so rate changes and cancellation take effect promptly.
type throttledReader struct {
	r       io.Reader
	ctx     context.Context
	wait    func(context.Context, int) error
	maxRead int
}

func (t *throttledReader) Read(p []byte) (int, error) {
	if t.maxRead > 0 && len(p) > t.maxRead {
		p = p[:t.maxRead]
	}
	n, err := t.r.Read(p)
	if n > 0 && t.wait != nil {
		if werr := t.wait(t.ctx, n); werr != nil {
			return n, werr
		}
	}
	return n, err
}

type throttledReadSeeker struct {
	r      io.Reader
	seeker io.Seeker
}

func (t *throttledReadSeeker) Read(p []byte) (int, error) { return t.r.Read(p) }
func (t *throttledReadSeeker) Seek(offset int64, whence int) (int64, error) {
	return t.seeker.Seek(offset, whence)
}

func (m *Manager) globalLimitRate() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bandwidthLimit
}

func (m *Manager) hasBandwidthLimit(mt *managedTask) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.bandwidthLimit > 0 {
		return true
	}
	return mt != nil && mt.limiter != nil && mt.limiter.Active()
}

func (m *Manager) waitBandwidth(ctx context.Context, mt *managedTask, n int) error {
	if n <= 0 {
		return nil
	}
	m.mu.Lock()
	global := m.globalLimiter
	var task *bandwidthLimiter
	if mt != nil {
		task = mt.limiter
	}
	m.mu.Unlock()
	if global != nil {
		if err := global.WaitN(ctx, n); err != nil {
			return err
		}
	}
	if task != nil {
		if err := task.WaitN(ctx, n); err != nil {
			return err
		}
	}
	return nil
}

// wrapThrottledReader wraps r when either the global or per-task limit is active.
func (m *Manager) wrapThrottledReader(ctx context.Context, mt *managedTask, r io.Reader) io.Reader {
	if !m.hasBandwidthLimit(mt) {
		return r
	}
	return &throttledReader{
		r:       r,
		ctx:     ctx,
		wait:    func(ctx context.Context, n int) error { return m.waitBandwidth(ctx, mt, n) },
		maxRead: throttledReadChunkSize,
	}
}

func (m *Manager) wrapThrottledReadSeeker(ctx context.Context, mt *managedTask, r io.ReadSeeker) io.ReadSeeker {
	if !m.hasBandwidthLimit(mt) {
		return r
	}
	return &throttledReadSeeker{
		r: &throttledReader{
			r:       r,
			ctx:     ctx,
			wait:    func(ctx context.Context, n int) error { return m.waitBandwidth(ctx, mt, n) },
			maxRead: throttledReadChunkSize,
		},
		seeker: r,
	}
}
