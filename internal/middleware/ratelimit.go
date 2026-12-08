package middleware

import (
	"net/http"
	"sync"
	"time"

	"portfolio-api/internal/httpx"
)

// Limiter is an in-memory, per-key token bucket. It refills one token every
// `every` and holds at most `burst` tokens. State is per-process, which is the
// right trade-off for a single-instance portfolio; swap in Redis if you scale out.
type Limiter struct {
	every time.Duration
	burst float64
	now   func() time.Time

	mu        sync.Mutex
	buckets   map[string]*bucket
	lastSweep time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

func NewLimiter(every time.Duration, burst int) *Limiter {
	return &Limiter{every: every, burst: float64(burst), now: time.Now, buckets: map[string]*bucket{}}
}

// Allow consumes a token for key, or reports how long until one is available.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()

	// Opportunistic cleanup of idle buckets: no background goroutine needed.
	if now.Sub(l.lastSweep) > 5*time.Minute {
		for k, b := range l.buckets {
			if now.Sub(b.last) > 10*time.Minute {
				delete(l.buckets, k)
			}
		}
		l.lastSweep = now
	}

	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens += float64(now.Sub(b.last)) / float64(l.every)
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
	b.last = now

	if b.tokens < 1 {
		return false, time.Duration((1 - b.tokens) * float64(l.every))
	}
	b.tokens--
	return true, 0
}

// RateLimit rejects requests over the limiter's budget with 429 + Retry-After.
func RateLimit(l *Limiter) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if ok, wait := l.Allow(httpx.ClientIP(r.Context())); !ok {
				httpx.WriteError(w, r, httpx.TooManyRequests(wait))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
