package server

import (
	"log/slog"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// clientLimiter wraps a rate.Limiter with a last-seen timestamp for cleanup.
type clientLimiter struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// RateLimiter manages a collection of rate limiters for different clients.
type RateLimiter struct {
	mu       sync.Mutex
	limiters map[string]*clientLimiter
	r        rate.Limit
	b        int
	logger   *slog.Logger
}

// NewRateLimiter creates a new RateLimiter with the specified requests per second
// and burst size. It also starts a background cleanup goroutine.
func NewRateLimiter(rps float64, burst int, logger *slog.Logger) *RateLimiter {
	rl := &RateLimiter{
		limiters: make(map[string]*clientLimiter),
		r:        rate.Limit(rps),
		b:        burst,
		logger:   logger,
	}

	go rl.cleanup()

	return rl
}

// Middleware returns a chi-compatible middleware that applies rate limiting.
// It identifies clients by API key ID if present in the context, otherwise
// it falls back to the remote address.
func (rl *RateLimiter) Middleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			identifier := r.RemoteAddr
			if keyInfo, ok := GetKeyInfo(r.Context()); ok {
				identifier = keyInfo.ID
			}

			limiter := rl.getLimiter(identifier)
			if !limiter.Allow() {
				rl.logger.Warn("rate limit exceeded",
					"identifier", identifier,
					"path", r.URL.Path,
				)
				JSONError(w, rl.logger, "too many requests", http.StatusTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func (rl *RateLimiter) getLimiter(id string) *rate.Limiter {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	v, ok := rl.limiters[id]
	if !ok {
		limiter := rate.NewLimiter(rl.r, rl.b)
		rl.limiters[id] = &clientLimiter{
			limiter:  limiter,
			lastSeen: time.Now(),
		}
		return limiter
	}

	v.lastSeen = time.Now()
	return v.limiter
}

// cleanup removes limiters that haven't been seen for over an hour.
func (rl *RateLimiter) cleanup() {
	ticker := time.NewTicker(time.Minute * 10)
	defer ticker.Stop()

	for range ticker.C {
		rl.mu.Lock()
		for id, client := range rl.limiters {
			if time.Since(client.lastSeen) > time.Hour {
				delete(rl.limiters, id)
			}
		}
		rl.mu.Unlock()
	}
}

