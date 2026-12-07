package handlers

import (
	"testing"
)

// wantToolSurface — эталонная спецификация поверхности инструментов (L10):
// полное множество инструментов, отдаваемых tools/list, в формате name → title.
// Все инструменты регистрируются статически на старте (L11: always_present).
var wantToolSurface = map[string]string{
	"search_documents":               "Search documents",
	"get_document_content":           "Get document content",
	"search_correspondents":          "Search correspondents",
	"get_documents_by_correspondent": "Get documents by correspondent",
	"list_tags":                      "List tags",
	"get_documents_by_tag":           "Get documents by tag",
	"fulltext_search":                "Full-text search",
}

func TestRegisteredTools_ReturnsFullSurface(t *testing.T) {
	t.Parallel()

	tools := RegisteredTools()

	if len(tools) != len(wantToolSurface) {
		t.Fatalf("RegisteredTools() returned %d tools, want %d (full surface)",
			len(tools), len(wantToolSurface))
	}

	got := make(map[string]string, len(tools))
	for _, tool := range tools {
		if tool.Name == "" {
			t.Error("registered tool has empty Name")
		}
		if tool.Title == "" {
			t.Errorf("registered tool %q has empty Title", tool.Name)
		}
		got[tool.Name] = tool.Title
	}

	for name, title := range wantToolSurface {
		gotTitle, ok := got[name]
		if !ok {
			t.Errorf("RegisteredTools() missing tool %q", name)
			continue
		}
		if gotTitle != title {
			t.Errorf("tool %q title = %q, want %q", name, gotTitle, title)
		}
	}
}

func TestRegisteredTools_ReturnsCopies(t *testing.T) {
	t.Parallel()

	first := RegisteredTools()
	if len(first) == 0 {
		t.Fatal("RegisteredTools() returned empty surface")
	}

	// Мутация возвращённой поверхности не должна портить источник правды
	// (регистрацию): поверхность должна быть глубокой копией.
	first[0].Name = "mutated"

	if got := RegisteredTools()[0].Name; got == "mutated" {
		t.Error("RegisteredTools() returned a shared, mutable reference (source of truth corrupted)")
	}
}
