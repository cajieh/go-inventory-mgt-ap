package inventory

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRateLimitAcrossRoutes(t *testing.T) {
	router, mock := setup(t)
	for range 5 {
		mock.ExpectQuery(listSQL).WillReturnRows(rows())
		request(t, router, "GET", collectionPath, "", 200)
	}

	// Switching methods, paths or forwarding headers doesn't grant another burst.
	req := httptest.NewRequest("PUT", itemPath, strings.NewReader(body))
	req.Header.Set("X-Forwarded-For", "203.0.113.17")
	req.Header.Set("X-Real-IP", "203.0.113.17")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	require.Equal(t, http.StatusTooManyRequests, res.Code)
	require.Equal(t, "1", res.Header().Get("Retry-After"))
	require.Equal(t, "application/json; charset=utf-8", res.Header().Get("Content-Type"))
	require.JSONEq(t, `{"code":429,"error":"Too many requests"}`, res.Body.String())

	mock.ExpectQuery(listSQL).WillReturnRows(rows())
	req = httptest.NewRequest("GET", collectionPath, nil)
	req.RemoteAddr = "198.51.100.8:1234"
	res = httptest.NewRecorder()
	router.ServeHTTP(res, req)
	require.Equal(t, http.StatusOK, res.Code)
}

func TestRateLimitRefill(t *testing.T) {
	now := time.Now()
	limiter := newIPLimiter(func() time.Time { return now })
	const ip = "192.0.2.1"
	for range 5 {
		require.True(t, limiter.allow(ip))
	}
	now = now.Add(999 * time.Millisecond)
	require.False(t, limiter.allow(ip))
	now = now.Add(time.Millisecond)
	require.True(t, limiter.allow(ip))
	require.False(t, limiter.allow(ip))

	now = now.Add(10 * time.Second)
	for range 5 {
		require.True(t, limiter.allow(ip))
	}
	require.False(t, limiter.allow(ip))
}

func TestRateLimitCleanup(t *testing.T) {
	now := time.Now()
	limiter := newIPLimiter(func() time.Time { return now })
	require.True(t, limiter.allow("192.0.2.1"))
	now = now.Add(clientIdleTime - time.Second)
	require.True(t, limiter.allow("192.0.2.2"))
	now = now.Add(time.Second)
	require.True(t, limiter.allow("192.0.2.3"))
	require.NotContains(t, limiter.clients, "192.0.2.1")
	require.Contains(t, limiter.clients, "192.0.2.2")
}

func TestConcurrentRateLimit(t *testing.T) {
	now := time.Now()
	limiter := newIPLimiter(func() time.Time { return now })
	results := make(chan bool, 32)
	for range cap(results) {
		go func() { results <- limiter.allow("192.0.2.1") }()
	}
	allowed := 0
	for range cap(results) {
		if <-results {
			allowed++
		}
	}
	require.Equal(t, 5, allowed)
}
