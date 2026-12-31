package domain

import (
	"context"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
)

func TestRequestIDContext(t *testing.T) {
	t.Parallel()

	t.Run("round-trips a request id", func(t *testing.T) {
		t.Parallel()

		ctx := WithRequestID(context.Background(), "req-123")
		if got := RequestIDFromContext(ctx); got != "req-123" {
			t.Errorf("RequestIDFromContext = %q, want %q", got, "req-123")
		}
	})

	t.Run("returns empty when not set", func(t *testing.T) {
		t.Parallel()

		if got := RequestIDFromContext(context.Background()); got != "" {
			t.Errorf("RequestIDFromContext = %q, want empty", got)
		}
	})

	t.Run("overwrites existing id", func(t *testing.T) {
		t.Parallel()

		ctx := WithRequestID(context.Background(), "first")
		ctx = WithRequestID(ctx, "second")
		if got := RequestIDFromContext(ctx); got != "second" {
			t.Errorf("RequestIDFromContext = %q, want %q", got, "second")
		}
	})
}

func TestSessionIDContext(t *testing.T) {
	t.Parallel()

	t.Run("round-trips a session id", func(t *testing.T) {
		t.Parallel()

		ctx := WithSessionID(context.Background(), "sess-1")
		if got := SessionIDFromContext(ctx); got != "sess-1" {
			t.Errorf("SessionIDFromContext = %q, want %q", got, "sess-1")
		}
	})

	t.Run("returns empty when not set", func(t *testing.T) {
		t.Parallel()

		if got := SessionIDFromContext(context.Background()); got != "" {
			t.Errorf("SessionIDFromContext = %q, want empty", got)
		}
	})
}

func TestWithSession(t *testing.T) {
	t.Parallel()

	entry := logrus.NewEntry(logrus.New())

	t.Run("adds request_id and session_id fields", func(t *testing.T) {
		t.Parallel()

		ctx := WithSessionID(WithRequestID(context.Background(), "req-9"), "sess-9")
		got := WithSession(ctx, entry)

		if got.Data["request_id"] != "req-9" {
			t.Errorf("request_id field = %v, want req-9", got.Data["request_id"])
		}
		if got.Data["session_id"] != "sess-9" {
			t.Errorf("session_id field = %v, want sess-9", got.Data["session_id"])
		}
	})

	t.Run("adds only request_id when no session", func(t *testing.T) {
		t.Parallel()

		got := WithSession(WithRequestID(context.Background(), "req-only"), entry)

		if got.Data["request_id"] != "req-only" {
			t.Errorf("request_id field = %v, want req-only", got.Data["request_id"])
		}
		if _, ok := got.Data["session_id"]; ok {
			t.Error("session_id field should be absent")
		}
	})

	t.Run("adds nothing when no ids in context", func(t *testing.T) {
		t.Parallel()

		got := WithSession(context.Background(), entry)
		if _, ok := got.Data["request_id"]; ok {
			t.Error("request_id field should be absent")
		}
	})
}

func TestWithRequestID_SanitizesLogInjection(t *testing.T) {
	t.Parallel()

	evil := "evil\nFAKE_LOG=1"
	ctx := WithRequestID(context.Background(), evil)
	got := RequestIDFromContext(ctx)
	if got == evil {
		t.Error("expected the stored request_id to be sanitized, got raw value")
	}
	if got != SanitizeLog(evil) {
		t.Errorf("RequestIDFromContext = %q, want sanitized %q", got, SanitizeLog(evil))
	}
	if strings.ContainsAny(got, "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x0a\x0b\x0c\x0d\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f\x7f") {
		t.Errorf("request_id still contains control characters: %q", got)
	}
}

func TestWithSessionID_SanitizesLogInjection(t *testing.T) {
	t.Parallel()

	evil := "sess\x1b[31mANSI\x7fINJECT"
	ctx := WithSessionID(context.Background(), evil)
	got := SessionIDFromContext(ctx)
	if got != SanitizeLog(evil) {
		t.Errorf("SessionIDFromContext = %q, want sanitized %q", got, SanitizeLog(evil))
	}
	if strings.ContainsAny(got, "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x0a\x0b\x0c\x0d\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f\x7f") {
		t.Errorf("session_id still contains control characters: %q", got)
	}
}
