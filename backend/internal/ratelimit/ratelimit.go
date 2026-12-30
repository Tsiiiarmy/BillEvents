// Package ratelimit is a token bucket: each key (an IP address, an account) has a
// bucket of tokens that refills slowly. Every attempt costs one. Empty bucket = wait.
package ratelimit

import (
	"sync"
	"time"
)

type bucket struct {
	tokens float64
	seen   time.Time
}

type Limiter struct {
	mu      sync.Mutex // many requests arrive at once: one at a time may touch the map
	buckets map[string]*bucket
	rate    float64 // tokens added per second
	burst   float64 // bucket size
	now     func() time.Time
}

// New allows `burst` attempts at once, then `perMinute` per minute after that.
func New(perMinute, burst int) *Limiter {
	return &Limiter{
		buckets: map[string]*bucket{},
		rate:    float64(perMinute) / 60,
		burst:   float64(burst),
		now:     time.Now,
	}
}

// Allow reports whether this key may make one more attempt right now.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	b := l.buckets[key]
	if b == nil {
		if len(l.buckets) > 50_000 { // never let the map grow without limit
			l.sweep(now)
		}
		b = &bucket{tokens: l.burst, seen: now}
		l.buckets[key] = b
	}
	// Refill for the time that passed, up to a full bucket.
	b.tokens = min(l.burst, b.tokens+now.Sub(b.seen).Seconds()*l.rate)
	b.seen = now

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// sweep forgets keys that have been quiet long enough to be full again.
func (l *Limiter) sweep(now time.Time) {
	full := time.Duration(l.burst/l.rate) * time.Second
	for k, b := range l.buckets {
		if now.Sub(b.seen) > full {
			delete(l.buckets, k)
		}
	}
}
