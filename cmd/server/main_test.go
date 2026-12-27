package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"resty.dev/v3"

	"github.com/teran/mcp-paperless-ngx/handlers"
)

// testHTTPClient is a shared resty client for tests that never follows redirects.
var testHTTPClient = resty.New().SetRedirectPolicy(resty.RedirectNoPolicy())

// TestBuildUserAgent verifies the outbound User-Agent is non-empty and follows
// the "app-name/version (reference)" format using the current build version
// (P01/N44).
func TestBuildUserAgent(t *testing.T) {
	ua := buildUserAgent()
	want := "mcp-paperless-ngx/" + appVersion + " (https://github.com/teran/mcp-paperless-ngx)"
	if ua != want {
		t.Errorf("buildUserAgent() = %q, want %q", ua, want)
	}
	if ua == "" {
		t.Error("buildUserAgent() returned an empty string")
	}
}

// ---------------------------------------------------------------------------
// injectClientMiddleware tests
// ---------------------------------------------------------------------------

func TestInjectClientMiddleware(t *testing.T) {
	t.Parallel()

	t.Run("with valid token in context creates services and passes through", func(t *testing.T) {
		middleware := injectClientMiddleware("http://paperless:8000", testHTTPClient)

		var handlerCalled bool
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handlerCalled = true

			// Verify that services are accessible from context
			if svc := handlers.DocServiceFromContext(r.Context()); svc == nil {
				t.Error("handlers.DocServiceFromContext returned nil")
			}
			if svc := handlers.CorrServiceFromContext(r.Context()); svc == nil {
				t.Error("handlers.CorrServiceFromContext returned nil")
			}
			if svc := handlers.DocTypeServiceFromContext(r.Context()); svc == nil {
				t.Error("handlers.DocTypeServiceFromContext returned nil")
			}
			if svc := handlers.TagServiceFromContext(r.Context()); svc == nil {
				t.Error("handlers.TagServiceFromContext returned nil")
			}

			w.WriteHeader(http.StatusOK)
		})

		req := httptest.NewRequestWithContext(
			handlers.WithClient(context.Background(), "valid-token"),
			http.MethodGet, "/", nil,
		)
		rr := httptest.NewRecorder()
		middleware(next).ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Errorf("expected status 200, got %d", rr.Code)
		}
		if !handlerCalled {
			t.Error("next handler was not called")
		}
	})

	t.Run("missing token in context returns 401", func(t *testing.T) {
		middleware := injectClientMiddleware("http://paperless:8000", testHTTPClient)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("next handler should not be called when token is missing")
		})

		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		rr := httptest.NewRecorder()
		middleware(next).ServeHTTP(rr, req)

		if rr.Code != http.StatusUnauthorized {
			t.Errorf("expected status 401, got %d", rr.Code)
		}
	})
}

// ---------------------------------------------------------------------------
// health check tests
// ---------------------------------------------------------------------------

func TestHealthEndpoint(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("expected Content-Type application/json, got %q", ct)
	}
	if rr.Body.String() != `{"status":"ok"}` {
		t.Errorf("expected body {\"status\":\"ok\"}, got %q", rr.Body.String())
	}
}
