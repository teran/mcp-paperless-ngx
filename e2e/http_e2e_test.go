//go:build e2e

package e2e

// HTTP-level end-to-end test that drives the REAL Streamable HTTP transport
// over the wire against an actual Paperless-ngx instance launched via
// go-docker-testsuite.
//
// Unlike e2e_test.go (which uses the in-memory MCP transport), this test
// composes the FULL HTTP MCP facade FROM LIBRARIES — the MCP Streamable HTTP
// handler plus the complete production middleware chain (recovery → request-id
// → metrics → rate-limit → body-limit → logging → token → service-injection) —
// mounted on a real httptest.Server. It does NOT launch the cmd/server binary
// and does NOT modify any production code. The Paperless-ngx API token obtained
// via createAPIToken is relayed as `Authorization: Bearer <token>` on every
// outbound MCP HTTP request by a test-local authenticated http.Client, so the
// whole real path (middleware → token relay → MCP → Paperless-ngx) is exercised.
//
// Requires Docker. Skipped when the container cannot be started (hermeticity).
//
// Run with: go test -tags e2e ./e2e/

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/time/rate"
	"resty.dev/v3"

	paperlessngx "github.com/teran/go-docker-testsuite/applications/paperless-ngx"
	"github.com/teran/go-docker-testsuite/images"

	"github.com/teran/mcp-paperless-ngx/application"
	"github.com/teran/mcp-paperless-ngx/handlers"
	infra "github.com/teran/mcp-paperless-ngx/infrastructure/paperless"
)

// bearerTransport is a test-local http.RoundTripper that injects the
// Paperless-ngx API token as an `Authorization: Bearer <token>` header on every
// HTTP request made by the MCP client. It replicates the real client's token
// relay (TokenMiddleware + infra client) across the wire.
type bearerTransport struct {
	base  http.RoundTripper
	token string
}

func (t *bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(clone)
}

// injectServicesMiddleware is a TEST-LOCAL middleware placed innermost in the
// chain, just outside the MCP Streamable HTTP handler, mirroring the role of
// main.go's injectClientMiddleware. TokenMiddleware (which runs before it) has
// already extracted the token into the request context; this middleware builds
// the real Paperless-ngx client and application services for that token and
// stores them in the context via handlers.ContextWithServices so that the
// context-resolving tool handlers (handlers.RegisterTools) can use them.
func injectServicesMiddleware(paperlessURL string, shared *resty.Client) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := handlers.ClientFromContext(r.Context())
			if token == "" {
				http.Error(w, "Missing token in context", http.StatusUnauthorized)
				return
			}

			client := infra.NewClient(paperlessURL, token, shared)
			docSvc := application.NewDocumentService(client)
			corrSvc := application.NewCorrespondentService(infra.NewCorrespondentRepo(client))
			docTypeSvc := application.NewDocumentTypeService(infra.NewDocumentTypeRepo(client))
			tagSvc := application.NewTagService(infra.NewTagRepo(client))

			ctx := handlers.ContextWithServices(r.Context(), docSvc, corrSvc, docTypeSvc, tagSvc)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// composeHTTPMCPFacade builds the full HTTP MCP facade from libraries (no
// cmd/server binary), mounts it on an httptest.Server, and returns both the
// server and a connected MCP client session that authenticates with the given
// Paperless-ngx API token over the real Streamable HTTP transport.
func composeHTTPMCPFacade(t *testing.T, ctx context.Context, paperlessURL, apiToken string) (*httptest.Server, *mcp.ClientSession) {
	t.Helper()

	srv := mcp.NewServer(&mcp.Implementation{Name: "e2e-http", Version: "test"}, &mcp.ServerOptions{
		Capabilities: &mcp.ServerCapabilities{
			Tools: &mcp.ToolCapabilities{ListChanged: false},
		},
	})

	// Register tools resolving services from the request context, exactly as
	// production does (handlers.RegisterTools). Services are injected by the
	// test-local injectServicesMiddleware below.
	promRegistry := prometheus.NewRegistry()
	metrics := handlers.NewMetrics(promRegistry)
	handlers.RegisterTools(srv, metrics)

	// Build the Streamable HTTP handler (as in cmd/server/main.go).
	mcpHandler := mcp.NewStreamableHTTPHandler(
		func(r *http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Stateless: true},
	)

	sharedResty := resty.New().SetRedirectPolicy(resty.RedirectNoPolicy())

	// Compose the full middleware chain (outermost → innermost), mirroring
	// cmd/server/main.go: recovery → request-id → metrics → rate-limit →
	// body-limit → logging → token → service-injection → MCP handler.
	handler := handlers.RecoveryMiddleware(
		handlers.RequestIDMiddleware(
			handlers.MetricsMiddleware(metrics)(
				handlers.RateLimitMiddleware(handlers.RateLimiterConfig{
					GlobalLimit:    rate.Limit(1000),
					GlobalBurst:    2000,
					PerClientLimit: rate.Limit(1000),
					PerClientBurst: 2000,
				})(
					handlers.BodyLimitMiddleware(handlers.DefaultMaxRequestBodySize)(
						handlers.LoggingMiddleware(
							handlers.TokenMiddleware(
								injectServicesMiddleware(paperlessURL, sharedResty)(mcpHandler),
							),
						),
					),
				),
			),
		),
	)

	// Health-check endpoint bypasses all middleware (as in main.go).
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.Handle("/", handler)

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	// MCP client over the real Streamable HTTP transport, authenticating with
	// the Paperless-ngx token on every request.
	authClient := &http.Client{
		Transport: &bearerTransport{base: http.DefaultTransport, token: apiToken},
	}
	transport := &mcp.StreamableClientTransport{
		Endpoint:             server.URL,
		HTTPClient:           authClient,
		MaxRetries:           1,
		DisableStandaloneSSE: true, // request/response only; no server-initiated events needed
	}

	cli := mcp.NewClient(&mcp.Implementation{Name: "e2e-http-client", Version: "test"}, nil)
	session, err := cli.Connect(ctx, transport, &mcp.ClientSessionOptions{})
	if err != nil {
		t.Fatalf("client connect over HTTP: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	return server, session
}

// TestHTTPEndToEnd exercises the whole HTTP MCP facade over the real Streamable
// HTTP transport: initialize, tools/list (the 7 declared tools), tools/call for
// search_documents, get_document_content and list_tags, plus an error path
// (non-existent document id) and the /healthz endpoint.
func TestHTTPEndToEnd(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Minute)
	defer cancel()

	app, err := paperlessngx.NewWithT(t, ctx, images.PaperlessNGX)
	if err != nil {
		t.Skipf("docker unavailable: %v", err)
	}

	baseURL := app.MustURL()
	username := app.Username()
	password := app.Password()

	unique := uniqueSuffix()
	corrName := "Correspondent " + unique
	tagName := "Tag " + unique
	docTitle := "Document " + unique
	fulltextWord := unique

	// Seed Paperless-ngx via its REST API.
	corrID := createCorrespondent(t, ctx, baseURL, username, password, corrName)
	tagID := createTag(t, ctx, baseURL, username, password, tagName)
	uploadDocument(t, ctx, baseURL, username, password, docTitle, fulltextWord, corrID, tagID)
	docID := waitForDocumentProcessed(t, ctx, baseURL, username, password, fulltextWord)

	apiToken := createAPIToken(t, ctx, baseURL, username, password)

	// Compose the full HTTP facade and connect the MCP client over the wire.
	server, session := composeHTTPMCPFacade(t, ctx, baseURL, apiToken)

	// tools/list — assert all 7 declared tools are served.
	listed, err := session.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools over HTTP: %v", err)
	}
	gotNames := make(map[string]bool, len(listed.Tools))
	for _, tool := range listed.Tools {
		gotNames[tool.Name] = true
	}
	wantTools := []string{
		"search_documents",
		"get_document_content",
		"search_correspondents",
		"get_documents_by_correspondent",
		"list_tags",
		"get_documents_by_tag",
		"fulltext_search",
	}
	for _, n := range wantTools {
		if !gotNames[n] {
			t.Errorf("tools/list over HTTP: missing tool %q in %d tools", n, len(listed.Tools))
		}
	}
	if len(listed.Tools) != len(wantTools) {
		t.Errorf("tools/list over HTTP: expected %d tools, got %d", len(wantTools), len(listed.Tools))
	}

	// search_documents — find the seeded document by title.
	searchDocs := callToolJSON[handlers.SearchDocumentsOutput](t, session, "search_documents", map[string]any{
		"query": docTitle,
	})
	if searchDocs.Total == 0 {
		t.Fatal("search_documents (HTTP): expected the seeded document, found none")
	}
	if !containsDoc(searchDocs.Results, docID) {
		t.Errorf("search_documents (HTTP): document id %d not found in results: %+v", docID, searchDocs.Results)
	}

	// get_document_content — retrieve the seeded document by id.
	var detail handlers.DocumentDetail
	mustUnmarshal(t, callToolText(t, session, "get_document_content", map[string]any{
		"document_id": docID,
	}), &detail)
	if detail.ID != docID {
		t.Errorf("get_document_content (HTTP): expected ID=%d, got %d", docID, detail.ID)
	}

	// list_tags — find the seeded tag by name.
	tags := callToolJSON[handlers.ListTagsOutput](t, session, "list_tags", map[string]any{
		"query": tagName,
	})
	if tags.Total == 0 {
		t.Errorf("list_tags (HTTP): expected the seeded tag, found none")
	}

	// search_correspondents — find the seeded correspondent by name.
	corr := callToolJSON[handlers.SearchCorrespondentsOutput](t, session, "search_correspondents", map[string]any{
		"query": corrName,
	})
	if corr.Total == 0 {
		t.Errorf("search_correspondents (HTTP): expected the seeded correspondent, found none")
	}

	// get_documents_by_correspondent — retrieve the seeded document by correspondent id.
	byCorr := callToolJSON[handlers.SearchDocumentsOutput](t, session, "get_documents_by_correspondent", map[string]any{
		"correspondent_id": corrID,
	})
	if !containsDoc(byCorr.Results, docID) {
		t.Errorf("get_documents_by_correspondent (HTTP): document id %d not found in results: %+v", docID, byCorr.Results)
	}

	// get_documents_by_tag — retrieve the seeded document by tag id.
	byTag := callToolJSON[handlers.SearchDocumentsOutput](t, session, "get_documents_by_tag", map[string]any{
		"tag_id": tagID,
	})
	if !containsDoc(byTag.Results, docID) {
		t.Errorf("get_documents_by_tag (HTTP): document id %d not found in results: %+v", docID, byTag.Results)
	}

	// fulltext_search — find the seeded document by its unique full-text word.
	fts := callToolJSON[handlers.FulltextSearchOutput](t, session, "fulltext_search", map[string]any{
		"query": fulltextWord,
	})
	if fts.Total == 0 {
		t.Errorf("fulltext_search (HTTP): expected the seeded document, found none")
	}

	// Error path — a non-existent document id must surface as an MCP error
	// (IsError=true) rather than a silent empty result.
	errRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_document_content",
		Arguments: map[string]any{"document_id": 99999999},
	})
	if err != nil {
		t.Fatalf("CallTool(get_document_content, non-existent id) returned transport error: %v", err)
	}
	if !errRes.IsError {
		t.Errorf("get_document_content (HTTP): expected IsError=true for a non-existent document_id, got content=%v", errRes.Content)
	}

	// /healthz returns 200 (bypasses all middleware).
	healthzResp, err := http.Get(server.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	_ = healthzResp.Body.Close()
	if healthzResp.StatusCode != http.StatusOK {
		t.Errorf("GET /healthz: expected 200, got %d", healthzResp.StatusCode)
	}
}
