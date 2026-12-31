package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/teran/mcp-paperless-ngx/domain"
)

func TestTokenMiddleware(t *testing.T) { //nolint:gocognit,maintidx
	t.Parallel()

	t.Run("Bearer token passes through", func(t *testing.T) {
		t.Parallel()

		var capturedToken string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedToken = ClientFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		})

		handler := TokenMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer my-secret-token")

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
		if capturedToken != "my-secret-token" {
			t.Errorf("expected token %q, got %q", "my-secret-token", capturedToken)
		}
	})

	t.Run("Token scheme (backwards compat) passes through", func(t *testing.T) {
		t.Parallel()

		var capturedToken string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedToken = ClientFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		})

		handler := TokenMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Token token-via-old-scheme")

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
		if capturedToken != "token-via-old-scheme" { //nolint:gosec
			t.Errorf("expected token %q, got %q", "token-via-old-scheme", capturedToken)
		}
	})

	t.Run("case-insensitive Bearer prefix", func(t *testing.T) {
		t.Parallel()

		var capturedToken string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedToken = ClientFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		})

		handler := TokenMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "BEARER uppercase-bearer")

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
		if capturedToken != "uppercase-bearer" {
			t.Errorf("expected token %q, got %q", "uppercase-bearer", capturedToken)
		}
	})

	t.Run("case-insensitive Token prefix", func(t *testing.T) {
		t.Parallel()

		var capturedToken string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedToken = ClientFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		})

		handler := TokenMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "TOKEN upper-token")

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
		if capturedToken != "upper-token" {
			t.Errorf("expected token %q, got %q", "upper-token", capturedToken)
		}
	})

	t.Run("Bearer token with whitespace trimmed", func(t *testing.T) {
		t.Parallel()

		var capturedToken string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedToken = ClientFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		})

		handler := TokenMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer   token-with-spaces   ")

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
		if capturedToken != "token-with-spaces" {
			t.Errorf("expected token %q, got %q", "token-with-spaces", capturedToken)
		}
	})

	t.Run("no Authorization header returns 401", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("next handler should not be called when header is missing")
		})

		handler := TokenMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		// No Authorization header set.

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", rr.Code)
		}
		body := rr.Body.String()
		if body != "Missing Authorization header\n" {
			t.Errorf("unexpected body: %q", body)
		}
	})

	t.Run("empty token returns 401", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("next handler should not be called with empty token")
		})

		handler := TokenMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer ")

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", rr.Code)
		}
		body := rr.Body.String()
		if body != "Invalid Authorization header format\n" {
			t.Errorf("unexpected body: %q", body)
		}
	})

	t.Run("just the word Bearer with no token returns 401", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("next handler should not be called")
		})

		handler := TokenMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer")

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", rr.Code)
		}
	})

	t.Run("invalid scheme returns 401", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("next handler should not be called with invalid scheme")
		})

		handler := TokenMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Basic dXNlcjpwYXNz")

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", rr.Code)
		}
		body := rr.Body.String()
		if body != "Invalid Authorization header format\n" {
			t.Errorf("unexpected body: %q", body)
		}
	})

	t.Run("malformed header returns 401", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("next handler should not be called with malformed header")
		})

		handler := TokenMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("Authorization", " Bearer leading-whitespace")

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", rr.Code)
		}
	})

	t.Run("token exceeding MaxTokenLength returns 401", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("next handler should not be called with oversized token")
		})

		handler := TokenMiddleware(next)

		longToken := strings.Repeat("A", MaxTokenLength+1)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+longToken)

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", rr.Code)
		}
	})

	t.Run("token at MaxTokenLength passes through", func(t *testing.T) {
		t.Parallel()

		var capturedToken string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedToken = ClientFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		})

		handler := TokenMiddleware(next)

		token := strings.Repeat("B", MaxTokenLength)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+token)

		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
		if capturedToken != token {
			t.Errorf("expected token of length %d, got length %d", MaxTokenLength, len(capturedToken))
		}
	})
}

// ============================================================
// BodyLimitMiddleware tests
// ============================================================

func TestBodyLimitMiddleware(t *testing.T) {
	t.Parallel()

	t.Run("small body passes through", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("unexpected error reading body: %v", err)
			}
			if string(body) != "hello" {
				t.Errorf("expected body %q, got %q", "hello", string(body))
			}
			w.WriteHeader(http.StatusOK)
		})

		handler := BodyLimitMiddleware(1024)(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader("hello"))
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
	})

	t.Run("body exceeding limit returns 413", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, err := io.ReadAll(r.Body)
			if err == nil {
				t.Error("expected error reading body exceeding limit, got nil")
			}
			if !MaxBytesError(err) {
				t.Errorf("expected MaxBytesError, got %T: %v", err, err)
			}
			w.WriteHeader(http.StatusRequestEntityTooLarge)
		})

		handler := BodyLimitMiddleware(5)(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader("hello world"))
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("expected status 413, got %d", rr.Code)
		}
	})

	t.Run("zero limit allows zero-length body", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatalf("unexpected error reading body: %v", err)
			}
			if len(body) != 0 {
				t.Errorf("expected empty body, got %q", string(body))
			}
			w.WriteHeader(http.StatusOK)
		})

		handler := BodyLimitMiddleware(0)(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", http.NoBody)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
	})

	t.Run("GET request with no body passes through", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		handler := BodyLimitMiddleware(1024)(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
	})
}

// ============================================================
// loggingResponseWriter tests
// ============================================================

func TestLoggingResponseWriter(t *testing.T) {
	t.Parallel()

	t.Run("captures status code and body size", func(t *testing.T) {
		t.Parallel()

		rr := httptest.NewRecorder()
		lrw := &loggingResponseWriter{
			ResponseWriter: rr,
			statusCode:     http.StatusOK,
		}

		lrw.WriteHeader(http.StatusCreated)
		n, err := lrw.Write([]byte("hello"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if n != 5 {
			t.Errorf("expected written bytes=5, got %d", n)
		}
		if lrw.statusCode != http.StatusCreated {
			t.Errorf("expected status code %d, got %d", http.StatusCreated, lrw.statusCode)
		}
		if lrw.bodySize != 5 {
			t.Errorf("expected body size 5, got %d", lrw.bodySize)
		}
	})

	t.Run("accumulates body size across multiple writes", func(t *testing.T) {
		t.Parallel()

		rr := httptest.NewRecorder()
		lrw := &loggingResponseWriter{
			ResponseWriter: rr,
			statusCode:     http.StatusOK,
		}

		_, _ = lrw.Write([]byte("abc"))
		_, _ = lrw.Write([]byte("def"))
		_, _ = lrw.Write([]byte("gh"))

		if lrw.bodySize != 8 {
			t.Errorf("expected body size 8, got %d", lrw.bodySize)
		}
	})

	t.Run("default status code is 200", func(t *testing.T) {
		t.Parallel()

		rr := httptest.NewRecorder()
		lrw := &loggingResponseWriter{
			ResponseWriter: rr,
			statusCode:     http.StatusOK,
		}

		_, _ = lrw.Write([]byte("data"))

		if lrw.statusCode != http.StatusOK {
			t.Errorf("expected default status %d, got %d", http.StatusOK, lrw.statusCode)
		}
	})
}

// ============================================================
// mcpRequestMethod tests
// ============================================================

func TestMCPRequestMethod(t *testing.T) {
	t.Parallel()

	t.Run("tools/call with tool name", func(t *testing.T) {
		t.Parallel()

		body := []byte(`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"search_documents","arguments":{"query":"test"}},"id":"1"}`)
		method := mcpRequestMethod(body)
		if method != "search_documents" {
			t.Errorf("expected 'search_documents', got %q", method)
		}
	})

	t.Run("initialize method", func(t *testing.T) {
		t.Parallel()

		body := []byte(`{"jsonrpc":"2.0","method":"initialize","params":{},"id":"1"}`)
		method := mcpRequestMethod(body)
		if method != "initialize" {
			t.Errorf("expected 'initialize', got %q", method)
		}
	})

	t.Run("tools/list method", func(t *testing.T) {
		t.Parallel()

		body := []byte(`{"jsonrpc":"2.0","method":"tools/list","id":"1"}`)
		method := mcpRequestMethod(body)
		if method != "tools/list" {
			t.Errorf("expected 'tools/list', got %q", method)
		}
	})

	t.Run("empty body returns empty_body", func(t *testing.T) {
		t.Parallel()

		method := mcpRequestMethod([]byte{})
		if method != "empty_body" {
			t.Errorf("expected 'empty_body', got %q", method)
		}
	})

	t.Run("nil body returns empty_body", func(t *testing.T) {
		t.Parallel()

		method := mcpRequestMethod(nil)
		if method != "empty_body" {
			t.Errorf("expected 'empty_body', got %q", method)
		}
	})

	t.Run("invalid JSON returns parse_error", func(t *testing.T) {
		t.Parallel()

		method := mcpRequestMethod([]byte(`not json`))
		if method != "parse_error" {
			t.Errorf("expected 'parse_error', got %q", method)
		}
	})

	t.Run("valid JSON with no method field returns no_method", func(t *testing.T) {
		t.Parallel()

		method := mcpRequestMethod([]byte(`{"foo":"bar"}`))
		if method != "no_method" {
			t.Errorf("expected 'no_method', got %q", method)
		}
	})

	t.Run("valid JSON with empty method returns no_method", func(t *testing.T) {
		t.Parallel()

		method := mcpRequestMethod([]byte(`{"jsonrpc":"2.0","method":"","id":"1"}`))
		if method != "no_method" {
			t.Errorf("expected 'no_method', got %q", method)
		}
	})
}

// ============================================================
// LoggingMiddleware tests
// ============================================================

// ============================================================
// checkBatchSize tests
// ============================================================

func TestCheckBatchSize(t *testing.T) {
	t.Parallel()

	t.Run("single request not a batch", func(t *testing.T) {
		t.Parallel()

		body := []byte(`{"jsonrpc":"2.0","method":"ping","id":1}`)
		if err := checkBatchSize(body); err != nil {
			t.Errorf("expected nil, got %v", err)
		}
	})

	t.Run("batch within limit", func(t *testing.T) {
		t.Parallel()

		items := make([]string, 50)
		for i := range items {
			items[i] = `{"jsonrpc":"2.0","method":"ping","id":` + fmt.Sprintf("%d", i+1) + `}`
		}
		body := []byte("[" + strings.Join(items, ",") + "]")
		if err := checkBatchSize(body); err != nil {
			t.Errorf("expected nil for batch size 50, got %v", err)
		}
	})

	t.Run("batch exactly at limit", func(t *testing.T) {
		t.Parallel()

		items := make([]string, MaxBatchSize)
		for i := range items {
			items[i] = `{"jsonrpc":"2.0","method":"ping","id":` + fmt.Sprintf("%d", i+1) + `}`
		}
		body := []byte("[" + strings.Join(items, ",") + "]")
		if err := checkBatchSize(body); err != nil {
			t.Errorf("expected nil for batch size %d, got %v", MaxBatchSize, err)
		}
	})

	t.Run("batch exceeding limit", func(t *testing.T) {
		t.Parallel()

		items := make([]string, MaxBatchSize+1)
		for i := range items {
			items[i] = `{"jsonrpc":"2.0","method":"ping","id":` + fmt.Sprintf("%d", i+1) + `}`
		}
		body := []byte("[" + strings.Join(items, ",") + "]")
		if err := checkBatchSize(body); err == nil {
			t.Errorf("expected error for batch size %d, got nil", MaxBatchSize+1)
		}
	})

	t.Run("empty body", func(t *testing.T) {
		t.Parallel()

		if err := checkBatchSize([]byte{}); err != nil {
			t.Errorf("expected nil for empty body, got %v", err)
		}
	})

	t.Run("malformed batch JSON", func(t *testing.T) {
		t.Parallel()

		body := []byte(`[invalid json`)
		if err := checkBatchSize(body); err != nil {
			t.Errorf("expected nil for malformed batch (caught downstream), got %v", err)
		}
	})
}

func TestLoggingMiddleware(t *testing.T) {
	t.Parallel()

	t.Run("logs tools/call method with payload sizes", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"1","result":{"content":"ok"}}`))
		})

		handler := LoggingMiddleware(next)

		body := `{"jsonrpc":"2.0","method":"tools/call","params":{"name":"search_documents","arguments":{"query":"test"}},"id":"1"}`
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(body))
		rr := httptest.NewRecorder()

		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
		if rr.Body.String() != `{"id":"1","result":{"content":"ok"}}` {
			t.Errorf("unexpected response body: %q", rr.Body.String())
		}
	})

	t.Run("preserves request body for downstream handlers", func(t *testing.T) {
		t.Parallel()

		var capturedBody []byte
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			capturedBody = body
			w.WriteHeader(http.StatusOK)
		})

		handler := LoggingMiddleware(next)

		body := `{"jsonrpc":"2.0","method":"initialize","params":{},"id":"1"}`
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(body))
		rr := httptest.NewRecorder()

		handler.ServeHTTP(rr, req)

		if string(capturedBody) != body {
			t.Errorf("expected body %q, got %q", body, string(capturedBody))
		}
	})

	t.Run("passes through on body read error", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		handler := LoggingMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
		rr := httptest.NewRecorder()

		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
	})

	t.Run("logs parse_error for non-JSON body", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		})

		handler := LoggingMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader("plain text body"))
		rr := httptest.NewRecorder()

		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
	})

	t.Run("logs empty_body for request with no body", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		})

		handler := LoggingMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", http.NoBody)
		rr := httptest.NewRecorder()

		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
	})
}

// ============================================================
// RecoveryMiddleware tests
// ============================================================

func TestRecoveryMiddleware(t *testing.T) {
	t.Parallel()

	t.Run("passes through normal request", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		})

		handler := RecoveryMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
		if rr.Body.String() != "ok" {
			t.Errorf("expected body %q, got %q", "ok", rr.Body.String())
		}
	})

	t.Run("recovers from panic", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			panic("test panic")
		})

		handler := RecoveryMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusInternalServerError {
			t.Errorf("expected status 500, got %d", rr.Code)
		}
		if rr.Body.String() != "Internal Server Error\n" {
			t.Errorf("expected body %q, got %q", "Internal Server Error\n", rr.Body.String())
		}
	})

	t.Run("recovers from nil panic", func(t *testing.T) {
		t.Parallel()

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var p *int
			_ = *p // intentional nil dereference
		})

		handler := RecoveryMiddleware(next)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusInternalServerError {
			t.Errorf("expected status 500, got %d", rr.Code)
		}
	})
}

func TestMaxBytesError(t *testing.T) {
	t.Parallel()

	t.Run("with MaxBytesError", func(t *testing.T) {
		t.Parallel()

		err := &http.MaxBytesError{Limit: 100}
		if !MaxBytesError(err) {
			t.Error("expected true for MaxBytesError")
		}
	})

	t.Run("with other error", func(t *testing.T) {
		t.Parallel()

		err := errors.New("some other error")
		if MaxBytesError(err) {
			t.Error("expected false for other error")
		}
	})

	t.Run("with nil", func(t *testing.T) {
		t.Parallel()

		if MaxBytesError(nil) {
			t.Error("expected false for nil")
		}
	})
}

// ============================================================
// RequestIDMiddleware, requestSource, mcpRequestArgs, newRequestID, outcomeForStatus
// ============================================================

func TestRequestIDMiddleware(t *testing.T) {
	t.Parallel()

	t.Run("reuses inbound X-Request-ID", func(t *testing.T) {
		t.Parallel()

		var captured string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			captured = domain.RequestIDFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("X-Request-ID", "inbound-id")
		rr := httptest.NewRecorder()
		RequestIDMiddleware(next).ServeHTTP(rr, req)

		if captured != "inbound-id" {
			t.Errorf("request_id = %q, want %q", captured, "inbound-id")
		}
	})

	t.Run("generates a fresh id when absent", func(t *testing.T) {
		t.Parallel()

		var captured string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			captured = domain.RequestIDFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		rr := httptest.NewRecorder()
		RequestIDMiddleware(next).ServeHTTP(rr, req)

		if captured == "" {
			t.Fatal("expected a generated request_id")
		}
	})

	t.Run("captures Mcp-Session-Id into context", func(t *testing.T) {
		t.Parallel()

		var capturedSID string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedSID = domain.SessionIDFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.Header.Set("Mcp-Session-Id", "sess-abc")
		rr := httptest.NewRecorder()
		RequestIDMiddleware(next).ServeHTTP(rr, req)

		if capturedSID != "sess-abc" {
			t.Errorf("session_id = %q, want %q", capturedSID, "sess-abc")
		}
	})
}

func TestNewRequestID(t *testing.T) {
	t.Parallel()

	id := newRequestID()
	if id == "" {
		t.Fatal("expected non-empty request id")
	}
	if other := newRequestID(); other == id {
		t.Error("expected two generated ids to differ")
	}
}

func TestRequestSource(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		headers    map[string]string
		remoteAddr string
		want       string
	}{
		{"x-real-ip alone", map[string]string{"X-Real-Ip": "10.1.1.1"}, "10.9.9.9:80", "10.1.1.1"},
		{"xff alone", map[string]string{"X-Forwarded-For": "10.2.2.2, 10.3.3.3"}, "10.9.9.9:80", "10.2.2.2, 10.3.3.3"},
		{"x-real-ip preferred over xff", map[string]string{"X-Real-Ip": "10.1.1.1", "X-Forwarded-For": "10.2.2.2"}, "10.9.9.9:80", "10.1.1.1,10.2.2.2"},
		{"fallback remote addr strips port", nil, "10.6.6.6:8080", "10.6.6.6"},
		{"fallback remote addr without port", nil, "10.7.7.7", "10.7.7.7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			req.RemoteAddr = tt.remoteAddr
			if got := requestSource(req); got != tt.want {
				t.Errorf("requestSource = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMCPRequestArgs(t *testing.T) {
	t.Parallel()

	t.Run("tools/call with arguments", func(t *testing.T) {
		t.Parallel()
		body := []byte(`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"search_documents","arguments":{"query":"test"}},"id":"1"}`)
		got := mcpRequestArgs(body)
		if got == nil {
			t.Fatal("expected non-nil args")
		}
		if s, ok := got.(string); !ok || s != `{"query":"test"}` {
			t.Errorf("args = %v, want query string", got)
		}
	})

	t.Run("non-tools/call returns nil", func(t *testing.T) {
		t.Parallel()
		body := []byte(`{"jsonrpc":"2.0","method":"initialize","params":{},"id":"1"}`)
		if got := mcpRequestArgs(body); got != nil {
			t.Errorf("expected nil, got %v", got)
		}
	})

	t.Run("tools/call without arguments returns nil", func(t *testing.T) {
		t.Parallel()
		body := []byte(`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"x"},"id":"1"}`)
		if got := mcpRequestArgs(body); got != nil {
			t.Errorf("expected nil, got %v", got)
		}
	})

	t.Run("malformed body returns nil", func(t *testing.T) {
		t.Parallel()
		if got := mcpRequestArgs([]byte(`not json`)); got != nil {
			t.Errorf("expected nil, got %v", got)
		}
	})

	t.Run("empty body returns nil", func(t *testing.T) {
		t.Parallel()
		if got := mcpRequestArgs(nil); got != nil {
			t.Errorf("expected nil, got %v", got)
		}
	})
}

func TestOutcomeForStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		code int
		want string
	}{
		{http.StatusOK, "success"},
		{http.StatusNotFound, "client_error"},
		{http.StatusInternalServerError, "server_error"},
		{http.StatusContinue, "other"},
	}
	for _, tt := range tests {
		if got := outcomeForStatus(tt.code); got != tt.want {
			t.Errorf("outcomeForStatus(%d) = %q, want %q", tt.code, got, tt.want)
		}
	}
}

// logCaptureHook is a thread-safe logrus hook that records every emitted
// entry so tests can assert on field values (e.g. that client-controlled
// values were sanitized before logging). It attaches to the standard logger,
// which is what the middleware uses via logrus.WithFields.
type logCaptureHook struct {
	mu      sync.Mutex
	entries []*logrus.Entry
}

func (h *logCaptureHook) Levels() []logrus.Level { return logrus.AllLevels }

func (h *logCaptureHook) Fire(e *logrus.Entry) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.entries = append(h.entries, e)
	return nil
}

func (h *logCaptureHook) snapshot() []*logrus.Entry {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]*logrus.Entry(nil), h.entries...)
}

// attachLogCapture registers a hook on the standard logger and restores the
// prior level and hooks when the test completes. Use only from non-parallel
// tests to avoid interfering with the shared global logger.
func attachLogCapture(t *testing.T, hook *logCaptureHook) {
	t.Helper()
	prevLevel := logrus.GetLevel()
	logrus.SetLevel(logrus.DebugLevel)
	logrus.AddHook(hook)
	t.Cleanup(func() {
		logrus.SetLevel(prevLevel)
		logrus.StandardLogger().ReplaceHooks(make(logrus.LevelHooks))
	})
}

func TestLoggingMiddleware_SanitizesSourceField(t *testing.T) {
	hook := &logCaptureHook{}
	attachLogCapture(t, hook)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := LoggingMiddleware(next)

	// A client-controlled X-Forwarded-For header carrying a log-injection
	// payload (newline + forged log line) must not reach the log verbatim.
	payload := "203.0.113.1\n[INJECTED] forged=log-line"
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/",
		strings.NewReader(`{"jsonrpc":"2.0","method":"initialize","params":{},"id":"1"}`))
	req.Header.Set("X-Forwarded-For", payload)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	want := SanitizeLog(payload)
	var found bool
	for _, e := range hook.snapshot() {
		v, ok := e.Data["source"]
		if !ok {
			continue
		}
		found = true
		s, ok := v.(string)
		if !ok {
			t.Errorf("source field is not a string: %T", v)
			continue
		}
		if s != want {
			t.Errorf("source field not sanitized: got %q, want %q", s, want)
		}
		if strings.ContainsAny(s, "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x0b\x0c\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f\x7f") {
			t.Errorf("source field still contains control characters: %q", s)
		}
	}
	if !found {
		t.Fatal("expected a log entry carrying a source field")
	}
}

func TestLoggingMiddleware_AccessLogAtInfoLevel(t *testing.T) {
	hook := &logCaptureHook{}
	attachLogCapture(t, hook)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := LoggingMiddleware(next)

	// A tools/call carrying a sensitive full-text search term: it must not
	// surface in the INFO access log, only in the DEBUG args record.
	body := `{"jsonrpc":"2.0","method":"tools/call","params":{"name":"search_documents","arguments":{"query":"classified-project"}},"id":"1"}`
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(body))
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	var accessEntry *logrus.Entry
	for _, e := range hook.snapshot() {
		if e.Message == "mcp_request" {
			accessEntry = e
			break
		}
	}
	if accessEntry == nil {
		t.Fatal("expected an mcp_request access-log entry")
	}
	if accessEntry.Level != logrus.InfoLevel {
		t.Errorf("mcp_request must be logged at info level, got %s", accessEntry.Level)
	}
	// L08 "redacted args": the info access log must not carry raw args.
	if raw, ok := accessEntry.Data["args"]; ok {
		t.Errorf("info access log must not carry raw args, got %v", raw)
	}
	if v, ok := accessEntry.Data["tool"]; !ok || v != "search_documents" {
		t.Errorf("info access log missing operation (tool) field, got %v", accessEntry.Data["tool"])
	}
	if v, ok := accessEntry.Data["outcome"]; !ok || v != "success" {
		t.Errorf("info access log missing outcome field, got %v", accessEntry.Data["outcome"])
	}

	// S14/T4: the raw sensitive search term appears only on the debug record.
	var argsEntry *logrus.Entry
	for _, e := range hook.snapshot() {
		if e.Message == "mcp_request_args" {
			argsEntry = e
			break
		}
	}
	if argsEntry == nil {
		t.Fatal("expected a debug-level mcp_request_args entry")
	}
	if argsEntry.Level != logrus.DebugLevel {
		t.Errorf("mcp_request_args must be logged at debug level, got %s", argsEntry.Level)
	}
	raw, ok := argsEntry.Data["args"].(string)
	if !ok {
		t.Fatalf("args field is not a string: %T", argsEntry.Data["args"])
	}
	if !strings.Contains(raw, "classified-project") {
		t.Errorf("debug args record missing sensitive search term, got %q", raw)
	}
}

func TestLoggingMiddleware_RejectedBatchLogsAtInfo(t *testing.T) {
	hook := &logCaptureHook{}
	attachLogCapture(t, hook)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := LoggingMiddleware(next)

	items := make([]string, MaxBatchSize+1)
	for i := range items {
		items[i] = `{"jsonrpc":"2.0","method":"ping","id":` + fmt.Sprintf("%d", i+1) + `}`
	}
	body := "[" + strings.Join(items, ",") + "]"
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(body))
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}

	for _, e := range hook.snapshot() {
		if e.Message == "mcp_request" && e.Data["outcome"] == "rejected_batch" {
			if e.Level != logrus.InfoLevel {
				t.Errorf("rejected_batch access log must be at info level, got %s", e.Level)
			}
			return
		}
	}
	t.Fatal("expected a rejected_batch mcp_request access-log entry at info level")
}

// controlChars â C0 (0x00-0x08, 0x0a-0x1f) + DEL (0x7f), ÐºÐ¾ÑÐ¾ÑÑÐµ Ð²ÑÑÐµÐ·Ð°ÐµÑ
// SanitizeLog; ÑÐ°Ð½Ð¸ÑÐ¸Ð·Ð¸ÑÐ¾Ð²Ð°Ð½Ð½Ð¾Ðµ Ð·Ð½Ð°ÑÐµÐ½Ð¸Ðµ Ð½Ðµ Ð´Ð¾Ð»Ð¶Ð½Ð¾ ÑÐ¾Ð´ÐµÑÐ¶Ð°ÑÑ Ð½Ð¸ Ð¾Ð´Ð½Ð¾Ð³Ð¾
// (Ð³Ð¾ÑÐ¸Ð·Ð¾Ð½ÑÐ°Ð»ÑÐ½Ð°Ñ ÑÐ°Ð±ÑÐ»ÑÑÐ¸Ñ 0x09 ÑÐ¾ÑÑÐ°Ð½ÑÐµÑÑÑ Ð¿Ð¾ Ð´Ð¸Ð·Ð°Ð¹Ð½Ñ).
const controlChars = "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x0a\x0b\x0c\x0d\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f\x7f"

func TestRequestIDMiddleware_KeepsNormalIDsUnchanged(t *testing.T) {
	t.Parallel()

	var gotID, gotSID string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = domain.RequestIDFromContext(r.Context())
		gotSID = domain.SessionIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "normal-request-123")
	req.Header.Set("Mcp-Session-Id", "normal-session-abc")
	rr := httptest.NewRecorder()
	RequestIDMiddleware(next).ServeHTTP(rr, req)

	if gotID != "normal-request-123" {
		t.Errorf("request_id = %q, want %q", gotID, "normal-request-123")
	}
	if gotSID != "normal-session-abc" {
		t.Errorf("session_id = %q, want %q", gotSID, "normal-session-abc")
	}
}

func TestRequestIDMiddleware_SanitizesInboundIDs(t *testing.T) {
	hook := &logCaptureHook{}
	attachLogCapture(t, hook)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertContextFieldFree(t, r.Context(), domain.RequestIDFromContext, "request_id")
		assertContextFieldFree(t, r.Context(), domain.SessionIDFromContext, "session_id")
		w.WriteHeader(http.StatusOK)
	})
	handler := RequestIDMiddleware(LoggingMiddleware(next))

	evilID := "evil\nFAKE_LOG=1"
	evilSID := "sess\x1b[31mINJECT\x7f"
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/",
		strings.NewReader(`{"jsonrpc":"2.0","method":"initialize","params":{},"id":"1"}`))
	req.Header.Set("X-Request-ID", evilID)
	req.Header.Set("Mcp-Session-Id", evilSID)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	// SPEC T3: Ð¿Ð¾Ð»Ñ request_id/session_id, ÑÐ¼Ð¸ÑÐµÐ½Ð½ÑÐµ Ð² ÐºÐ°Ð¶Ð´Ð¾Ð¹ ÑÑÑÐ¾ÐºÐµ
	// mcp_request, Ð¾Ð±ÑÐ·Ð°Ð½Ñ Ð±ÑÑÑ ÑÐ²Ð¾Ð±Ð¾Ð´Ð½Ñ Ð¾Ñ control-ÑÐ¸Ð¼Ð²Ð¾Ð»Ð¾Ð² (Ð½ÐµÑ log injection).
	wantID := SanitizeLog(evilID)
	wantSID := SanitizeLog(evilSID)
	var found bool
	for _, e := range hook.snapshot() {
		if e.Message != "mcp_request" {
			continue
		}
		found = true
		assertFieldSanitized(t, e, "request_id", wantID)
		assertFieldSanitized(t, e, "session_id", wantSID)
	}
	if !found {
		t.Fatal("expected an mcp_request access-log entry")
	}
}

// assertContextFieldFree fails the test if the value returned by get for ctx
// still contains any control character (i.e. was not sanitized at the storage
// boundary). name is used only for the failure message.
func assertContextFieldFree(t *testing.T, ctx context.Context, get func(context.Context) string, name string) {
	t.Helper()
	if got := get(ctx); strings.ContainsAny(got, controlChars) {
		t.Errorf("context %s contains control chars: %q", name, got)
	}
}

// assertFieldSanitized fails the test if the log entry field key is missing,
// is not a string, differs from want, or still contains a control character.
func assertFieldSanitized(t *testing.T, e *logrus.Entry, key, want string) {
	t.Helper()
	v, ok := e.Data[key]
	if !ok {
		t.Errorf("mcp_request entry missing %s field", key)
		return
	}
	s, ok := v.(string)
	if !ok {
		t.Errorf("%s not a string: %T", key, v)
		return
	}
	if s != want {
		t.Errorf("emitted %s = %q, want sanitized %q", key, s, want)
	}
	if strings.ContainsAny(s, controlChars) {
		t.Errorf("emitted %s still contains control chars: %q", key, s)
	}
}
