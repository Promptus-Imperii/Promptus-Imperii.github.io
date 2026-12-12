package main

import (
	"sync"
	"time"
)

// rateLimit allows burst requests at once and then one per every.
type rateLimit struct {
	every time.Duration
	burst int
}

// signupLimit is a circuit breaker for the mail relay, far above real traffic: even an intro
// event doesn't bring 100 signups at once. It is global, because behind Cloudflare the backend
// can't tell visitors apart. A script can drain it and block signups for a while, but each
// signup costs it a solved captcha, and nothing reaches anyone but the secretary.
var signupLimit = rateLimit{every: 5 * time.Second, burst: 100}

// limiter is a token bucket. Its used tokens refill at one per every.
type limiter struct {
	mu    sync.Mutex
	limit rateLimit
	used  float64
	last  time.Time
}

func newLimiter(l rateLimit) *limiter { return &limiter{limit: l} }

// allow takes a token if there is one.
func (l *limiter) allow(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.last.IsZero() && now.After(l.last) {
		l.used = max(0, l.used-float64(now.Sub(l.last))/float64(l.limit.every))
	}
	l.last = now
	if l.used+1 > float64(l.limit.burst) {
		return false
	}
	l.used++
	return true
}
