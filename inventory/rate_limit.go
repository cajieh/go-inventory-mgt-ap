package inventory

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

const (
	requestInterval = time.Second
	requestBurst    = 5
	clientIdleTime  = time.Minute
)

type clientLimit struct {
	bucket   *rate.Limiter
	lastSeen time.Time
}

type ipLimiter struct {
	mu        sync.Mutex
	clients   map[string]*clientLimit
	nextSweep time.Time
	now       func() time.Time
}

func newIPLimiter(now func() time.Time) *ipLimiter {
	return &ipLimiter{clients: make(map[string]*clientLimit), now: now}
}

func (l *ipLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	// Sweep on demand so the router doesn't need a background goroutine.
	if !now.Before(l.nextSweep) {
		for key, client := range l.clients {
			if now.Sub(client.lastSeen) >= clientIdleTime {
				delete(l.clients, key)
			}
		}
		l.nextSweep = now.Add(clientIdleTime)
	}

	client := l.clients[ip]
	if client == nil {
		client = &clientLimit{bucket: rate.NewLimiter(rate.Every(requestInterval), requestBurst)}
		l.clients[ip] = client
	}
	client.lastSeen = now
	return client.bucket.AllowN(now, 1)
}

func (l *ipLimiter) middleware(c *gin.Context) {
	if !l.allow(c.ClientIP()) {
		c.Header("Retry-After", "1")
		jsonError(c, http.StatusTooManyRequests, "Too many requests")
	}
}
