package handlers

import (
	"strings"
	"testing"
)

// TestServerInstructions_CoversInvariants проверяет, что server-level instructions
// (N63), отдаваемые клиентам в InitializeResult.instructions, покрывают три
// инварианта: read-only relay, группировку инструментов по доменам и
// предупреждение об обращении с токеном/секретами.
func TestServerInstructions_CoversInvariants(t *testing.T) {
	t.Parallel()

	if ServerInstructions == "" {
		t.Fatal("ServerInstructions is empty — server-level instructions (N63) not set")
	}

	lower := strings.ToLower(ServerInstructions)

	// Инвариант: read-only, прозрачный relay/прокси.
	if !strings.Contains(lower, "read-only") {
		t.Errorf("ServerInstructions missing read-only relay invariant\nInstructions:\n%s", ServerInstructions)
	}
	if !strings.Contains(lower, "relay") && !strings.Contains(lower, "proxy") {
		t.Errorf("ServerInstructions missing relay/proxy framing\nInstructions:\n%s", ServerInstructions)
	}

	// Группировка инструментов по доменам: документы, корреспонденты, теги.
	groupCount := 0
	for _, group := range []string{"document", "correspondent", "tag"} {
		if strings.Contains(lower, group) {
			groupCount++
		}
	}
	if groupCount < 2 {
		t.Errorf("ServerInstructions missing grouping across document/correspondent/tag domains (found %d)\nInstructions:\n%s",
			groupCount, ServerInstructions)
	}

	// Предупреждение о токене: не хранить/не логировать/не возвращать.
	if !strings.Contains(lower, "token") {
		t.Errorf("ServerInstructions missing token warning\nInstructions:\n%s", ServerInstructions)
	}

	// Предупреждение о секретах/учётных данных.
	if !strings.Contains(lower, "secret") &&
		!strings.Contains(lower, "authorization") &&
		!strings.Contains(lower, "logged") {
		t.Errorf("ServerInstructions missing credential/secret-handling warning\nInstructions:\n%s", ServerInstructions)
	}
}
