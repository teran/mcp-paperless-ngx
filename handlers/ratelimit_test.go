package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

func TestNewRateLimiterEviction(t *testing.T) {
	t.Parallel()

	cfg := RateLimiterConfig{
		GlobalLimit:    rate.Limit(100),
		GlobalBurst:    100,
		PerClientLimit: rate.Limit(10),
		PerClientBurst: 10,
	}
	rl := NewRateLimiter(cfg)
	defer rl.Stop()

	// Add some client entries.
	rl.Allow("10.0.0.1")
	rl.Allow("10.0.0.2")

	rl.mu.Lock()
	if len(rl.clients) != 2 {
		t.Errorf("expected 2 clients before eviction, got %d", len(rl.clients))
	}
	// Simulate expired entries by backdating lastSeen.
	rl.clients["10.0.0.1"].lastSeen = time.Now().Add(-clientTTL - time.Minute)
	rl.clients["10.0.0.2"].lastSeen = time.Now().Add(-clientTTL - time.Minute)
	rl.mu.Unlock()

	// Run eviction.
	rl.evictExpired()

	rl.mu.Lock()
	if len(rl.clients) != 0 {
		t.Errorf("expected 0 clients after eviction, got %d", len(rl.clients))
	}
	rl.mu.Unlock()
}

func TestRateLimiter_Stop(t *testing.T) {
	t.Parallel()

	cfg := RateLimiterConfig{
		GlobalLimit:    rate.Limit(100),
		GlobalBurst:    100,
		PerClientLimit: rate.Limit(10),
		PerClientBurst: 10,
	}
	rl := NewRateLimiter(cfg)
	rl.Stop() // should not panic or deadlock

	// After Stop the limiter should still accept requests gracefully
	// (eviction goroutine is stopped but Allow still works).
	if !rl.Allow("10.0.0.1") {
		t.Errorf("expected Allow to return true after Stop")
	}
}

func TestRateLimitMiddleware(t *testing.T) {
	t.Parallel()

	t.Run("allows requests within global limit", func(t *testing.T) {
		t.Parallel()

		cfg := RateLimiterConfig{
			GlobalLimit:    rate.Limit(100),
			GlobalBurst:    100,
			PerClientLimit: rate.Limit(10),
			PerClientBurst: 10,
		}
		handler := RateLimitMiddleware(cfg)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		for range 5 {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			req.RemoteAddr = "10.0.0.1:12345"
			rr := httptest.NewRecorder()
			handler(next).ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", rr.Code)
			}
		}
	})

	t.Run("rate limits different clients independently", func(t *testing.T) {
		t.Parallel()

		cfg := RateLimiterConfig{
			GlobalLimit:    rate.Limit(100),
			GlobalBurst:    100,
			PerClientLimit: rate.Limit(1),
			PerClientBurst: 1,
		}
		handler := RateLimitMiddleware(cfg)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		// Second request from same IP should be rate limited
		{
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			req.RemoteAddr = "10.0.0.1:12345"
			rr := httptest.NewRecorder()
			handler(next).ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Errorf("first request: expected 200, got %d", rr.Code)
			}
		}
		{
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			req.RemoteAddr = "10.0.0.1:12345"
			rr := httptest.NewRecorder()
			handler(next).ServeHTTP(rr, req)
			if rr.Code != http.StatusTooManyRequests {
				t.Errorf("second request: expected 429, got %d", rr.Code)
			}
		}
	})

	t.Run("different IPs are independently limited", func(t *testing.T) {
		t.Parallel()

		cfg := RateLimiterConfig{
			GlobalLimit:    rate.Limit(100),
			GlobalBurst:    100,
			PerClientLimit: rate.Limit(1),
			PerClientBurst: 1,
		}
		handler := RateLimitMiddleware(cfg)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		for _, ip := range []string{"10.0.0.1:12345", "10.0.0.2:12345"} {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			req.RemoteAddr = ip
			rr := httptest.NewRecorder()
			handler(next).ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Errorf("first request from %s: expected 200, got %d", ip, rr.Code)
			}
		}
	})

	t.Run("respects X-Client-IP header over X-Forwarded-For", func(t *testing.T) {
		t.Parallel()

		cfg := RateLimiterConfig{
			GlobalLimit:    rate.Limit(100),
			GlobalBurst:    100,
			PerClientLimit: rate.Limit(1),
			PerClientBurst: 1,
		}
		handler := RateLimitMiddleware(cfg)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		{
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			req.RemoteAddr = "10.0.0.1:12345"
			req.Header.Set("X-Client-Ip", "203.0.113.1")
			req.Header.Set("X-Forwarded-For", "10.0.0.1")
			rr := httptest.NewRecorder()
			handler(next).ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Errorf("first request: expected 200, got %d", rr.Code)
			}
		}
		// Second request with same X-Client-IP should be blocked (per-client limit=1)
		{
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			req.RemoteAddr = "10.0.0.2:12345"
			req.Header.Set("X-Client-Ip", "203.0.113.1")
			rr := httptest.NewRecorder()
			handler(next).ServeHTTP(rr, req)
			if rr.Code != http.StatusTooManyRequests {
				t.Errorf("second request with same X-Client-IP: expected 429, got %d", rr.Code)
			}
		}
		// Request with different X-Client-IP should be allowed
		{
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			req.RemoteAddr = "10.0.0.3:12345"
			req.Header.Set("X-Client-Ip", "203.0.113.2")
			rr := httptest.NewRecorder()
			handler(next).ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Errorf("request from different X-Client-IP: expected 200, got %d", rr.Code)
			}
		}
	})

	t.Run("respects X-Forwarded-For header", func(t *testing.T) {
		t.Parallel()

		cfg := RateLimiterConfig{
			GlobalLimit:    rate.Limit(100),
			GlobalBurst:    100,
			PerClientLimit: rate.Limit(1),
			PerClientBurst: 1,
		}
		handler := RateLimitMiddleware(cfg)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		{
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			req.RemoteAddr = "10.0.0.1:12345"
			req.Header.Set("X-Forwarded-For", "203.0.113.1")
			rr := httptest.NewRecorder()
			handler(next).ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Errorf("first request: expected 200, got %d", rr.Code)
			}
		}
		{
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			req.RemoteAddr = "10.0.0.1:12345"
			req.Header.Set("X-Forwarded-For", "203.0.113.1")
			rr := httptest.NewRecorder()
			handler(next).ServeHTTP(rr, req)
			if rr.Code != http.StatusTooManyRequests {
				t.Errorf("second request from same X-Forwarded-For: expected 429, got %d", rr.Code)
			}
		}
	})

	t.Run("global limit blocks all clients", func(t *testing.T) {
		t.Parallel()

		cfg := RateLimiterConfig{
			GlobalLimit:    rate.Limit(1),
			GlobalBurst:    1,
			PerClientLimit: rate.Limit(10),
			PerClientBurst: 10,
		}
		handler := RateLimitMiddleware(cfg)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		// First request from any client is allowed
		{
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			req.RemoteAddr = "10.0.0.1:12345"
			rr := httptest.NewRecorder()
			handler(next).ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Errorf("first request: expected 200, got %d", rr.Code)
			}
		}

		// Second request from different client is blocked by global rate
		{
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			req.RemoteAddr = "10.0.0.2:12345"
			rr := httptest.NewRecorder()
			handler(next).ServeHTTP(rr, req)
			if rr.Code != http.StatusTooManyRequests {
				t.Errorf("second request: expected 429, got %d", rr.Code)
			}
		}
	})
}

func TestRateLimitMiddleware_SanitizesClientIPField(t *testing.T) {
	hook := &logCaptureHook{}
	attachLogCapture(t, hook)

	// A global limit of zero forces every request to be rejected so the
	// "rate_limit exceeded" warn log is emitted with a client-controlled IP.
	cfg := RateLimiterConfig{
		GlobalLimit:    rate.Limit(0),
		GlobalBurst:    0,
		PerClientLimit: rate.Limit(0),
		PerClientBurst: 0,
	}
	handler := RateLimitMiddleware(cfg)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// X-Forwarded-For with a log-injection payload; the client_ip field must
	// be sanitized before logging.
	payload := "203.0.113.1\n[INJECTED] forged=log-line"
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
	req.Header.Set("X-Forwarded-For", payload)
	rr := httptest.NewRecorder()
	handler(next).ServeHTTP(rr, req)

	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", rr.Code)
	}

	want := SanitizeLog(payload)
	var found bool
	for _, e := range hook.snapshot() {
		v, ok := e.Data["client_ip"]
		if !ok {
			continue
		}
		found = true
		s, ok := v.(string)
		if !ok {
			t.Errorf("client_ip field is not a string: %T", v)
			continue
		}
		if s != want {
			t.Errorf("client_ip field not sanitized: got %q, want %q", s, want)
		}
		if strings.ContainsAny(s, "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x0b\x0c\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f\x7f") {
			t.Errorf("client_ip field still contains control characters: %q", s)
		}
	}
	if !found {
		t.Fatal("expected a log entry carrying a client_ip field")
	}
}
