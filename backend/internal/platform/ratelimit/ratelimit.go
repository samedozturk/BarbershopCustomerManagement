package ratelimit

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxClients = 10000

type bucket struct {
	started time.Time
	count   int
}

type Limiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	clients map[string]bucket
}

func New(limit int, window time.Duration) *Limiter {
	return &Limiter{limit: limit, window: window, clients: make(map[string]bucket)}
}

func (l *Limiter) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if retryAfter, allowed := l.allow(clientIP(r)); !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = fmt.Fprintln(w, `{"error":"too many requests"}`)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (l *Limiter) allow(ip string) (int, bool) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	b, exists := l.clients[ip]
	if !exists && len(l.clients) >= maxClients {
		for key, old := range l.clients {
			if now.Sub(old.started) >= l.window {
				delete(l.clients, key)
			}
		}
		if len(l.clients) >= maxClients {
			return int(l.window.Seconds()), false
		}
	}
	if !exists || now.Sub(b.started) >= l.window {
		l.clients[ip] = bucket{started: now, count: 1}
		return 0, true
	}
	if b.count >= l.limit {
		remaining := l.window - now.Sub(b.started)
		return max(1, int((remaining+time.Second-1)/time.Second)), false
	}
	b.count++
	l.clients[ip] = b
	return 0, true
}

// shortcut: trusts RemoteAddr and does not support forwarded headers; configure trusted proxies before deploying behind one.
func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}
