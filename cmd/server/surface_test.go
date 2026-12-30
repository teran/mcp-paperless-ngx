package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/teran/mcp-paperless-ngx/config"
	"github.com/teran/mcp-paperless-ngx/handlers"
)

// wantToolNames — ожидаемые имена инструментов для проверки стартового лога
// поверхности (L10/N45). Дублирует спецификацию из handlers.
var wantToolNames = []string{
	"search_documents",
	"get_document_content",
	"search_correspondents",
	"get_documents_by_correspondent",
	"list_tags",
	"get_documents_by_tag",
	"fulltext_search",
}

func TestLogToolSurface_Enabled(t *testing.T) {
	var buf bytes.Buffer
	logrus.SetOutput(&buf)
	logrus.SetLevel(logrus.InfoLevel)
	logrus.SetFormatter(&logrus.TextFormatter{DisableTimestamp: true})

	cfg := &config.Config{PaperlessURL: "http://x", LogLevel: "info"}
	logToolSurface(cfg, handlers.RegisteredTools())

	out := buf.String()

	for _, name := range wantToolNames {
		if !lineContains(out, name) {
			t.Errorf("surface log missing tool %q; output:\n%s", name, out)
		}
	}

	if got := countLines(out, "registered tool"); got != len(wantToolNames) {
		t.Errorf("got %d surface log lines, want %d; output:\n%s",
			got, len(wantToolNames), out)
	}

	// L11: все инструменты статические — каждая запись несёт always_present=true.
	if !lineContains(out, "always_present=true") {
		t.Errorf("surface log missing always_present=true (L11); output:\n%s", out)
	}
}

func TestLogToolSurface_DefaultEnabled(t *testing.T) {
	var buf bytes.Buffer
	logrus.SetOutput(&buf)
	logrus.SetLevel(logrus.InfoLevel)
	logrus.SetFormatter(&logrus.TextFormatter{DisableTimestamp: true})

	// Поверхность логируется всегда: logging включён по умолчанию (L02).
	cfg := &config.Config{PaperlessURL: "http://x"} // LogLevel не задан
	logToolSurface(cfg, handlers.RegisteredTools())

	if out := buf.String(); out == "" {
		t.Error("surface log must be emitted when logging is default-enabled")
	}
	for _, name := range wantToolNames {
		if !lineContains(buf.String(), name) {
			t.Errorf("surface log missing tool %q; output:\n%s", name, buf.String())
		}
	}
}

func TestStartupInit_NoOutboundRequests(t *testing.T) {
	// A02: инициализация поверхности локальна — ни одного outbound-запроса
	// к Paperless на старте (ни при регистрации, ни при логе поверхности).
	var hits atomic.Int64
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer backend.Close()

	var buf bytes.Buffer
	logrus.SetOutput(&buf)
	logrus.SetLevel(logrus.InfoLevel)
	logrus.SetFormatter(&logrus.TextFormatter{DisableTimestamp: true})

	cfg := &config.Config{PaperlessURL: backend.URL, LogLevel: "info"}

	// Локальная инициализация: собираем стек обработчиков (регистрирует все
	// инструменты) и логируем поверхность.
	_ = buildHandlers(cfg, newSharedHTTPClient())
	logToolSurface(cfg, handlers.RegisteredTools())

	if hits.Load() != 0 {
		t.Errorf("startup init made %d outbound request(s) to Paperless (A02); want 0",
			hits.Load())
	}
	if buf.Len() == 0 {
		t.Error("expected surface log lines during startup init")
	}
}

func lineContains(s, substr string) bool {
	return countLines(s, substr) > 0
}

func countLines(s, substr string) int {
	if s == "" {
		return 0
	}
	n := 0
	for _, line := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		if strings.Contains(line, substr) {
			n++
		}
	}
	return n
}
