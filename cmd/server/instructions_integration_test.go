package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/teran/mcp-paperless-ngx/handlers"
)

// TestBuildHandlers_InitializeCarriesInstructions — сквозная проверка, что
// buildHandlers (cmd/server/main.go) прошивает server-level instructions (N63)
// в InitializeResult.instructions через реальный HTTP+SSE initialize-запрос.
func TestBuildHandlers_InitializeCarriesInstructions(t *testing.T) {
	t.Parallel()

	cfg := testConfig()
	h := buildHandlers(cfg, newSharedHTTPClient())

	srv := httptest.NewServer(h.main)
	defer srv.Close()

	body := `{"jsonrpc":"2.0","method":"initialize","id":1,"params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test-client","version":"1"}}}`

	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer test-token")

	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("initialize request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	respBody, _ := io.ReadAll(resp.Body)

	// SSE-ответ: строки "event: ..." и "data: <json>". Извлекаем data-полезную
	// нагрузку (тот же паттерн, что в TestBuildHandlers_Integration_ToolsList).
	dataLine := ""
	for _, line := range strings.Split(string(respBody), "\n") {
		if strings.HasPrefix(line, "data:") {
			dataLine = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			break
		}
	}
	if dataLine == "" {
		t.Fatalf("no SSE data payload in initialize response: %q", respBody)
	}

	var msg struct {
		Result struct {
			Instructions string `json:"instructions"`
		} `json:"result"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(dataLine), &msg); err != nil {
		t.Fatalf("failed to unmarshal initialize response %q: %v", dataLine, err)
	}
	if msg.Error != nil {
		t.Fatalf("initialize returned error: %+v", msg.Error)
	}
	if msg.Result.Instructions == "" {
		t.Fatal("InitializeResult.instructions is empty (N63)")
	}
	// Проверка сквозной проводки: служебное значение в точности равно
	// источнику правды handlers.ServerInstructions.
	if msg.Result.Instructions != handlers.ServerInstructions {
		t.Errorf("served instructions != handlers.ServerInstructions\nserved: %q", msg.Result.Instructions)
	}
}
