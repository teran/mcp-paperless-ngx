package handlers

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// wantToolGuidance — эталонная спецификация расширенных (обогащённых) описаний
// инструментов (M08/N09): для каждого инструмента перечислены обязательные
// подстроки usage-guidance, которые должны присутствовать в Description.
// Проверка на подстроки (а не на полные строки) делает тест устойчивым к
// переформулировке, но ловит удаление/вырождение guidance.
var wantToolGuidance = map[string][]string{
	"search_documents":               {"tag_ids", "AND", "100"},
	"get_document_content":           {"document_id", "content"},
	"search_correspondents":          {"correspondent_id"},
	"get_documents_by_correspondent": {"correspondent_id", "search_correspondents", "100"},
	"list_tags":                      {"tag_id"},
	"get_documents_by_tag":           {"tag_id", "list_tags", "100"},
	"fulltext_search":                {"query", "highlights"},
}

// minGuidanceLen — санитарный минимум длины: обогащённое описание не может быть
// однострочным резюме. Основную защиту дают обязательные подстроки выше.
const minGuidanceLen = 40

func TestRegisteredTools_EnrichedDescriptions(t *testing.T) {
	t.Parallel()

	tools := RegisteredTools()
	byName := make(map[string]*mcp.Tool, len(tools))
	for _, tool := range tools {
		if tool.Name == "" {
			t.Error("registered tool has empty Name")
		}
		byName[tool.Name] = tool
	}

	for name, required := range wantToolGuidance {
		t.Run(name, func(t *testing.T) {
			tool, ok := byName[name]
			if !ok {
				t.Fatalf("registered surface missing tool %q", name)
			}

			// M08/N09: Description обогащён usage-guidance, а не пустой однострочник.
			if tool.Description == "" {
				t.Fatalf("tool %q has empty Description", name)
			}
			if len(tool.Description) < minGuidanceLen {
				t.Errorf("tool %q Description too short (%d < %d chars) — expected enriched usage guidance",
					name, len(tool.Description), minGuidanceLen)
			}

			lower := strings.ToLower(tool.Description)
			for _, want := range required {
				if !strings.Contains(lower, strings.ToLower(want)) {
					t.Errorf("tool %q Description missing required guidance %q\nDescription: %q",
						name, want, tool.Description)
				}
			}

			// Read-only инвариант на уровне инструмента закреплён в аннотациях
			// (readOnlyAnnotations), а не в тексте описания.
			if tool.Annotations == nil {
				t.Errorf("tool %q has nil Annotations", name)
			} else if !tool.Annotations.ReadOnlyHint {
				t.Errorf("tool %q not marked read-only (ReadOnlyHint=false)", name)
			}
		})
	}
}
