# MCP Paperless-ngx — Specification

## Overview

An MCP (Model Context Protocol) server for [Paperless-ngx](https://docs.paperless-ngx.com/).  
This server exposes Paperless-ngx functionality through the MCP protocol using **Streamable HTTP** transport (remote mode), allowing AI assistants to interact with a Paperless-ngx document management system.

## Key Differentiators

- **Remote (HTTP) transport** — uses MCP Streamable HTTP protocol; not stdio-bound.
- **Token from request headers** — the Paperless-ngx API token is read from the `Authorization` header of each MCP request, not from an environment variable. This enables per-user authentication in multi-tenant setups.
- **Transparent token relay** — the MCP server never inspects or validates the token; it passes it through to Paperless-ngx, which handles all authentication and authorization.

## Architectural Notes

The server follows a standard hexagonal (ports & adapters) architecture with a middleware chain for cross-cutting concerns. Services are injected into request context and extracted by tool handlers at runtime — a pragmatic pattern for stateless MCP servers where handler registration is declarative. This is a normal and intentional design choice for a read-only proxy of this scale; no additional state management, caching, or orchestration layer is required.

## Architecture

```
┌──────────────────┐      MCP (Streamable HTTP)      ┌───────────────────────┐
│  MCP Client      │  ◄──────────────────────────►   │  mcp-paperless-ngx    │
│  (AI Assistant)  │     Authorization: Bearer <tok>  │  (Go server)          │
└──────────────────┘                                   └──────┬────────────────
                                                              │ HTTP (Token auth)
                                                              ▼
                                                   ┌───────────────────────┐
                                                   │  Paperless-ngx        │
                                                   │  REST API             │
                                                   └───────────────────────┘
```

## Technology Stack

| Component         | Choice                                                          |
|-------------------|-----------------------------------------------------------------|
| Language          | Go                                                              |
| MCP SDK           | `github.com/modelcontextprotocol/go-sdk`                        |
| Transport         | Streamable HTTP (MCP spec 2025-03-26+, remote-capable)          |
| HTTP Router       | `net/http` standard library + middleware pattern                |
| Tool Registration | `handlers/registration.go` — `RegisterTools()` function         |
| Metrics           | Prometheus (Go runtime + custom MCP metrics) on port 8081       |

## Configuration (Environment Variables)

| Variable               | Required | Default | Description                          |
|------------------------|----------|---------|--------------------------------------|
| `PAPERLESS_URL`        | Yes      | —       | Base URL of the Paperless-ngx instance (e.g. `http://paperless:8000`) |
| `LISTEN_ADDR`          | No       | `:8080` | TCP address to listen on             |
| `PROMETHEUS_METRICS_ADDR` | No    | `:8081` | TCP address for the Prometheus `/metrics` endpoint (separate HTTP server, no auth) |
| `RATE_LIMIT_GLOBAL`    | No       | `100`   | Global rate limit (requests/second)  |
| `RATE_LIMIT_PER_CLIENT`| No       | `10`    | Per-client IP rate limit (requests/second) |
| `WRITE_TIMEOUT`        | No       | `300`   | HTTP write timeout in seconds (0 disables) |
| `LOG_LEVEL`            | No       | `info`  | Logging level (`debug`, `info`, `warn`, `error`). Logging is enabled by default and writes to stdout; set to change verbosity. |
| `LOG_FILENAME`         | No       | (empty → stdout) | Optional file path to write logs to instead of stdout. **Caveat:** the Docker image runs as `nobody` (uid 65534) from `scratch`; a path that user cannot write to causes a fatal startup error. |
| `LOG_FORMAT`           | No       | `text`  | Log output format: `text` or `json`. |

The Paperless-ngx API token is **not** set via environment variables. It is supplied per-request in the `Authorization` header as `Bearer <token>` (the SDK also accepts `Token <token>` for Paperless-ngx compatibility).

The MCP server listens on the `/mcp` HTTP path via the Streamable HTTP handler.

## MCP Tools

### 1. `search_documents`

Search documents with configurable filters.

**Input**:

| Parameter          | Type   | Required | Description                                        |
|--------------------|--------|----------|----------------------------------------------------|
| `query`            | string | no       | Full-text search query                             |
| `correspondent_id` | int    | no       | Filter by correspondent ID                         |
| `tag_ids`          | []int  | no       | Filter by tag IDs (AND semantics — doc must have all) |
| `created_after`    | string | no       | Filter by creation date (ISO 8601, e.g. `2024-01-01`) |
| `created_before`   | string | no       | Filter by creation date (ISO 8601)                 |
| `page`             | int    | no       | Page number (default: 1)                           |
| `page_size`        | int    | no       | Results per page (default: 25, max: 100)           |

**Output**: Paginated list of document summaries (id, title, correspondent, correspondent_name, document_type, document_type_name, tags, created, mime_type, archive_serial_number, page_count).

**Annotations (hints)**: `readOnlyHint: true`, `idempotentHint: true`, `destructiveHint: false`, `openWorldHint: false`.

**Instructions**: Use this as the primary way to find documents. `query` is a full-text search against Paperless-ngx; `correspondent_id` and `tag_ids` narrow the result set. `tag_ids` uses AND semantics — a document must have **all** listed tags. `created_after`/`created_before` are ISO 8601 dates. Pagination via `page`/`page_size` (default 25, max 100). Safe to call repeatedly; it never mutates state.

---

### 2. `get_document_content`

Retrieve the full text content (OCR text) of a specific document.

**Input**:

| Parameter    | Type | Required | Description            |
|--------------|------|----------|------------------------|
| `document_id` | int  | yes      | ID of the document     |

**Output**: Full document details including OCR text, metadata, tags, correspondent name, document_type name, page count, archive serial number, original file name, creation date, modification date, and added date.

| Field                 | Type   | Description                                  |
|-----------------------|--------|----------------------------------------------|
| `id`                  | int    | Document ID                                  |
| `title`               | string | Document title                               |
| `content`             | string | Full OCR text content                        |
| `correspondent`       | *int   | Correspondent ID (nullable)                  |
| `correspondent_name`  | string | Correspondent display name (resolved)        |
| `document_type`       | *int   | Document type ID (nullable)                  |
| `document_type_name`  | string | Document type display name (resolved)        |
| `tags`                | []int  | Tag IDs                                      |
| `created`             | string | Creation date (ISO 8601)                     |
| `modified`            | string | Last modification date (ISO 8601)            |
| `added`               | string | Date added to Paperless-ngx (ISO 8601)       |
| `archive_serial_number` | *int | Archive serial number (nullable)             |
| `original_file_name`  | string | Original uploaded file name                  |
| `mime_type`           | string | MIME type (e.g. `application/pdf`)           |
| `page_count`          | *int   | Number of pages (nullable)                   |

**Annotations (hints)**: `readOnlyHint: true`, `idempotentHint: true`, `destructiveHint: false`, `openWorldHint: false`.

**Instructions**: Retrieves the full OCR text and metadata of a single document. `document_id` is required and must reference an existing document; a non-existent ID yields an error. The `content` field may be large (up to the 100 MB response limit). Prefer `search_documents`/`fulltext_search` to locate documents first, then use this to fetch full content. Never called to modify a document.

---

### 3. `search_correspondents`

Search correspondents by name.

**Input**:

| Parameter | Type   | Required | Description                        |
|-----------|--------|----------|------------------------------------|
| `query`   | string | yes      | Name search query (substring match) |
| `page`    | int    | no       | Page number (default: 1)           |
| `page_size` | int  | no       | Results per page (default: 25)     |

**Output**: List of matching correspondents (id, name, slug, document_count).

**Annotations (hints)**: `readOnlyHint: true`, `idempotentHint: true`, `destructiveHint: false`, `openWorldHint: false`.

**Instructions**: Finds correspondents by name (`query`, substring match). Use this to resolve a human-readable correspondent name into its numeric `correspondent_id` before passing it to `search_documents` or `get_documents_by_correspondent`. Pagination via `page`/`page_size` (default 25). Read-only — never creates or edits correspondents.

---

### 4. `get_documents_by_correspondent`

List documents associated with a specific correspondent.

**Input**:

| Parameter         | Type | Required | Description                              |
|-------------------|------|----------|------------------------------------------|
| `correspondent_id` | int  | yes      | ID of the correspondent                  |
| `page`            | int  | no       | Page number (default: 1)                 |
| `page_size`       | int  | no       | Results per page (default: 25, max: 100) |

**Output**: Paginated list of documents for the given correspondent (id, title, correspondent, correspondent_name, document_type, document_type_name, tags, created, mime_type, archive_serial_number, page_count).

**Annotations (hints)**: `readOnlyHint: true`, `idempotentHint: true`, `destructiveHint: false`, `openWorldHint: false`.

**Instructions**: Lists documents belonging to a specific correspondent. `correspondent_id` is required (resolve it via `search_correspondents`). Returns the same document-summary shape as `search_documents`. Pagination via `page`/`page_size` (default 25, max 100). Read-only.

---

### 5. `list_tags`

Retrieve the full list of tags.

**Input**:

| Parameter   | Type   | Required | Description                            |
|-------------|--------|----------|----------------------------------------|
| `query`     | string | no       | Filter tags by name (substring match)  |
| `page`      | int    | no       | Page number (default: 1)               |
| `page_size` | int    | no       | Results per page (default: 25)         |

**Output**: List of tags (id, name, color, is_inbox_tag, document_count).

**Annotations (hints)**: `readOnlyHint: true`, `idempotentHint: true`, `destructiveHint: false`, `openWorldHint: false`.

**Instructions**: Returns the full list of tags; optional `query` filters by tag name (substring match). Use this to resolve a tag name into its numeric `tag_id` before filtering documents by tag. Pagination via `page`/`page_size` (default 25). Read-only — never creates or edits tags.

---

### 6. `get_documents_by_tag`

List documents associated with a specific tag.

**Input**:

| Parameter   | Type | Required | Description                              |
|-------------|------|----------|------------------------------------------|
| `tag_id`    | int  | yes      | ID of the tag                            |
| `page`      | int  | no       | Page number (default: 1)                 |
| `page_size` | int  | no       | Results per page (default: 25, max: 100) |

**Output**: Paginated list of documents for the given tag (id, title, correspondent, correspondent_name, document_type, document_type_name, tags, created, mime_type, archive_serial_number, page_count).

**Annotations (hints)**: `readOnlyHint: true`, `idempotentHint: true`, `destructiveHint: false`, `openWorldHint: false`.

**Instructions**: Lists documents carrying a specific tag. `tag_id` is required (resolve it via `list_tags`). Returns the same document-summary shape as `search_documents`. Pagination via `page`/`page_size` (default 25, max 100). Read-only.

---

### 7. `fulltext_search`

Performs a full-text search across all documents.

**Input**:

| Parameter   | Type   | Required | Description                              |
|-------------|--------|----------|------------------------------------------|
| `query`     | string | yes      | Full-text search query                   |
| `page`      | int    | no       | Page number (default: 1)                 |
| `page_size` | int    | no       | Results per page (default: 25, max: 100) |

**Output**: Paginated list of document results with search highlights (id, title, correspondent, correspondent_name, document_type, document_type_name, tags, created, highlights).

**Annotations (hints)**: `readOnlyHint: true`, `idempotentHint: true`, `destructiveHint: false`, `openWorldHint: false`.

**Instructions**: Performs a full-text search across all documents and returns matches with `highlights` showing where the query terms appear. `query` is required. Use this when you need ranked full-text results with context snippets; for structured filtering by correspondent/tags use `search_documents`. Pagination via `page`/`page_size` (default 25, max 100). Read-only.

---

## Middleware Chain

The server applies seven middleware layers to every HTTP request, executed in this order (outermost first). The first two layers are the cheapest checks and prevent resource exhaustion before any body parsing or token extraction occurs.

### 1. RecoveryMiddleware (`handlers/middleware.go`)

Catches panics in any downstream handler via `defer recover()`, logs the panic, and returns **500 Internal Server Error**. Without this middleware any panic in an HTTP goroutine would crash the entire server.

### 2. RequestIDMiddleware (`handlers/middleware.go`)

Generates a per-request `request_id` for every request, reusing an inbound `X-Request-ID` header when present (e.g. from a reverse proxy), and threads it through the request context (L9/G11). It also captures the MCP session id from the `Mcp-Session-Id` header into the context when present. Placed as the second layer, directly inside `RecoveryMiddleware`, so the request correlation id is available to every downstream layer (including the client logger and the access-log line).

### 3. MetricsMiddleware (`handlers/metrics.go`)

Tracks the number of in-flight requests using the `mcp_active_requests` Prometheus gauge. The gauge is incremented before calling the next handler and decremented via `defer` — guaranteeing cleanup even if a downstream handler panics. This middleware does **not** read the request body; per-tool metrics (request count and duration) are recorded by `WrapToolHandler` at the handler registration level where the tool name is a hardcoded constant.

Custom Prometheus metrics exposed on the metrics server:

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `mcp_tool_requests_total` | Counter | `{tool, status_class}` | Per-tool request count |
| `mcp_tool_duration_seconds` | Histogram | `{tool}` | Per-tool request duration (DefBuckets: .005–10s) |
| `mcp_active_requests` | Gauge | — | Current in-flight requests |

Standard Go runtime metrics (`go_goroutines`, `go_memstats_*`, `go_gc_*`, etc.) are also available at the `/metrics` endpoint.

The observability server (bound to `PROMETHEUS_METRICS_ADDR`, default `:8081`) serves more than Prometheus metrics. In addition to `GET /metrics` it exposes CPU/heap profiling endpoints under `/debug/pprof/` (`/debug/pprof/`, `/debug/pprof/cmdline`, `/debug/pprof/profile`, `/debug/pprof/symbol`, `/debug/pprof/trace`) and three plain-200 liveness/readiness probes: `GET /healthz`, `GET /readyz`, `GET /startz`. The server is stateless with no startup outbound dependency, so each probe simply returns `{"status":"ok"}`. The main MCP port additionally serves `GET /healthz` (bypassing all middleware, so load balancers and orchestrators always get a 200 while the process is alive). Like the metrics endpoint, the pprof and probe endpoints are served without authentication and must be firewalled or bound to loopback in production.

### 4. RateLimitMiddleware (`handlers/ratelimit.go`)

Implements two-tier token-bucket rate limiting using `golang.org/x/time/rate`:
- **Global limit** (default 100 rps, configurable via `RATE_LIMIT_GLOBAL`) — prevents overall request flooding.
- **Per-client limit** (default 10 rps, configurable via `RATE_LIMIT_PER_CLIENT`) — per-IP limiting using `RemoteAddr` or proxy headers (`X-Client-IP` highest priority, then `X-Forwarded-For` first IP in chain).

Returns **429 Too Many Requests** when the limit is exceeded. Placed early because it is a cheap check — no body reading or header parsing is required.

### 5. BodyLimitMiddleware (`handlers/middleware.go`)

Limits the request body size to 1 MB using `http.MaxBytesReader`, preventing resource exhaustion from large requests. Placed before `LoggingMiddleware` so that `io.ReadAll` in the logging layer is bounded — a maliciously large payload is rejected by `MaxBytesReader` before the logging middleware reads it into memory.

### 6. LoggingMiddleware (`handlers/middleware.go`)

Reads and buffers the request body to parse the JSON-RPC method name (and tool name for `tools/call` requests). Validates that batch JSON-RPC requests do not exceed `MaxBatchSize` (100), rejecting larger batches with **400 Bad Request** to prevent amplification attacks. Then measures request duration and captures the HTTP status code and response body size via a wrapped `ResponseWriter`. Logs a single line at INFO level with the `mcp_log` prefix:

```
INFO mcp_log http_method=<HTTP method> path=<request path> method=<name> duration=<Go duration> req_size=<bytes> resp_size=<bytes> status=<HTTP code>
```

For `tools/call` requests, the `method` field reports the tool name (e.g. `search_documents`). For requests where parsing fails, the `method` field reports one of:
- `empty_body` — request body is nil or zero-length
- `parse_error` — body is not valid JSON
- `no_method` — body is valid JSON but the `method` field is empty or missing

The `Authorization` header (Bearer token) is **never** logged — only the HTTP method, path, MCP method name, timing, body sizes, and HTTP status code are recorded. All log strings are sanitized via `handlers.SanitizeLog` to remove control characters (0x00-0x1f, 0x7f) that could be used for log injection.

### 7. TokenMiddleware (`handlers/middleware.go`)

Extracts the Paperless-ngx API token from the `Authorization` header. Supports both `Bearer <token>` and `Token <token>` schemes (case-insensitive). The token length is validated against `MaxTokenLength` (512 bytes) to prevent DoS via oversized headers. The raw token string is stored in the request context. Returns **401 Unauthorized** if the header is missing, malformed, or exceeds the maximum length.

### 8. injectClientMiddleware (`cmd/server/main.go`)

Retrieves the token from the context (placed there by `TokenMiddleware`). Creates the Paperless-ngx API client using a shared `resty` client with:
- **Redirects disabled** (`resty.RedirectNoPolicy()`) — prevents credential forwarding via redirects.
- **Shared Transport** with connection pooling (`MaxIdleConns=100`, `IdleConnTimeout=90s`).
- **Streaming response-body cap** (100 MB): `doRequest` sets `SetResponseBodyLimit(maxResponseBodySize+1)`, so resty truncates reads at the cap *while the body is streamed* and an oversized body is rejected before being fully buffered — prevents memory-exhaustion DoS from oversized OCR text (T6).
Creates four application services (`DocumentService`, `CorrespondentService`, `DocumentTypeService`, `TagService`), then stores them in the request context for downstream tool handlers. Returns **401 Unauthorized** if the token is absent from context.

No token verification is performed by this server — authentication and authorization are delegated entirely to the Paperless-ngx backend. The MCP server is a transparent proxy for the token.

## Authentication Flow

1. MCP Client sends a POST request to the Streamable HTTP endpoint.
2. The `Authorization: Bearer <paperless-api-token>` header is included in the request.
3. `RecoveryMiddleware` wraps the chain — catches any panic in downstream layers.
4. `RequestIDMiddleware` generates (or reuses an inbound `X-Request-ID`) a per-request `request_id` and captures `Mcp-Session-Id` into the request context.
5. `MetricsMiddleware` increments the `mcp_active_requests` gauge (no body reads).
6. `RateLimitMiddleware` checks the request against global and per-client rate limits. Returns **429 Too Many Requests** if exceeded.
7. `BodyLimitMiddleware` enforces the 1 MB request body limit, preventing large payloads from reaching downstream layers.
8. `LoggingMiddleware` reads and buffers the bounded body, records the MCP method name and request size, validates batch size (max 100), and starts the duration timer (without logging the token).
9. `TokenMiddleware` extracts the token from the header (validates length ≤ 512 bytes) and stores it in the request context.
10. `injectClientMiddleware` creates a Paperless-ngx API client with a shared `http.Client` (connection pooling, redirect protection, response body limit), and builds application services, storing them in the context.
11. Tool handlers retrieve services from context and call the Paperless-ngx API using the token. Each tool handler is wrapped with `WrapToolHandler` which records per-tool metrics (request counter and duration histogram) with the hardcoded tool name.
12. On response, `LoggingMiddleware` emits the INFO log line with duration, response size, and HTTP status.
13. On completion, `MetricsMiddleware` decrements the `mcp_active_requests` gauge (via deferred call).
14. The token is never stored on the server — it exists only as long as the request is being processed.

## Graceful Shutdown (A07)

The server supports graceful shutdown on **SIGTERM** and **SIGINT** (`cmd/server/main.go`, `run()`). On receipt of either signal (or a fatal server error), the process:

1. Creates a shutdown context bounded by a **30-second drain timeout** (`context.WithTimeout(context.Background(), 30*time.Second)`).
2. Calls `mainServer.Shutdown(shutdownCtx)` on the MCP server (`:8080`, `LISTEN_ADDR`) **first**.
3. Calls `metricsServer.Shutdown(shutdownCtx)` on the observability server (`:8081`, `PROMETHEUS_METRICS_ADDR`) **second**.
4. Logs `server stopped gracefully` on completion.

Both servers are started on dedicated goroutines, and a buffered error channel (`errCh`, capacity 2) captures a fatal `ListenAndServe` error from either server; a `select` waits on the signal channel or the error channel before initiating shutdown. `http.ErrServerClosed` is ignored in the listener goroutines (a normal shutdown outcome), so a clean drain does not surface as an error. Shutdown order is deliberate: the main MCP handler (which may be mid-request, in-flight against Paperless-ngx) is drained before the observability endpoints are torn down. If either `Shutdown` exceeds the 30 s drain window it returns an error, which is logged (not fatal) — the process exits after the attempt.

| Aspect | Value | Source |
|--------|-------|--------|
| Signals | `SIGTERM`, `SIGINT` | `cmd/server/main.go` (`signal.Notify`) |
| Drain timeout | 30 s | `cmd/server/main.go` (`shutdownCtx`) |
| Shutdown order | MCP server first, then metrics server | `cmd/server/main.go` (`run`) |
| Error channel | Buffered, capacity 2 | `cmd/server/main.go` (`errCh`) |

## Reliability Decision Gate: Outbound Retry Policy (X06)

This section records the explicit retry-vs-fail-fast decision for **outbound** calls to the Paperless-ngx REST API, so the policy is auditable rather than implicit in configuration.

**Policy: bounded retry.** The shared resty client is configured with a **retry count of 2** and a **base retry wait of 200 ms** (`newSharedHTTPClient` in `cmd/server/main.go`):

```go
resty.New().
    SetTimeout(30 * time.Second).
    SetRetryCount(2).
    SetRetryWaitTime(200 * time.Millisecond).
    SetRedirectPolicy(resty.RedirectNoPolicy()).
    SetTransport(...)
```

| Parameter | Value | Source |
|-----------|-------|--------|
| Request timeout | 30 s | `cmd/server/main.go` (`SetTimeout`) |
| Retry count | 2 (up to 3 total attempts) | `cmd/server/main.go` (`SetRetryCount`) |
| Base retry wait | 200 ms | `cmd/server/main.go` (`SetRetryWaitTime`) |
| Retry trigger | Network/transport errors only (resty default); **no** status-code-based retry condition is registered | `cmd/server/main.go`; `infrastructure/paperless/client.go` (`doRequest`) |
| Backoff | Linear (resty default `waitTime × attempt`), **no jitter** | `cmd/server/main.go` |
| `Retry-After` | **Not** honored (no `SetRetryAfterFunc`) | `cmd/server/main.go` |
| Redirects | Disabled (`RedirectNoPolicy`) — no credential forwarding | `cmd/server/main.go` |

**Bounded-backoff rationale:** retries are bounded (2 retries, 3 attempts), so a single MCP request cannot stall indefinitely against an unhealthy upstream; `SetTimeout(30s)` bounds each attempt and the per-request MCP context bounds the whole operation. Retrying transient network failures (connection refused, dropped keep-alive) is safe for this workload because all tools are **read-only GET requests** (idempotent — a retry cannot double-apply a mutation).

**Recorded gaps (deliberate, N26-style):** the policy is documented as-is where it diverges from the ideal bounded-backoff recipe. Retries currently:

- Do **not** add **jitter** to the linear backoff — under a thundering herd of concurrent requests, synchronized retries could re-collide on the upstream. A future hardening could add `SetBackoff` with exponential backoff plus jitter.
- Do **not** honor the `Retry-After` header on upstream 429/503 responses (no status-based retry condition is registered at all, so such responses are returned to the caller as `isError: true`).
- Are **silent** — resty performs retries transparently and the client emits only a single final `outbound http request` log record at **debug** level (`infrastructure/paperless/client.go`). Individual retry attempts are not logged, so a retry storm is not directly observable. A future hardening could log each retry attempt (method, path, attempt, wait, status) at debug level.

These gaps are recorded as an explicit, accepted trade-off: none is currently required for correctness (all tools are read-only and retries are bounded), but each is a candidate hardening if upstream reliability or observability requirements change. No silent retry hides data loss — a request that fails after all retries is surfaced to the caller as an MCP `isError: true` (see Error Handling).

## Concurrency Boundary (A08)

This section records the server's inbound concurrency model and the explicit limits that bound it.

**Model:** the server follows the standard Go `net/http` concurrency model — **one goroutine per connection/request** (the default `http.Server` behavior; no worker pool or semaphore caps the total number of concurrent handler goroutines). Concurrency is therefore bounded indirectly by the rate-limit, body-limit, batch-limit, and timeout controls below rather than by an explicit goroutine cap.

**Inbound limits:**

| Limit | Value | Enforcement | Source |
|-------|-------|-------------|--------|
| Global rate limit | 100 rps (burst 200, 2×) | Token bucket (`golang.org/x/time/rate`), `RATE_LIMIT_GLOBAL` | `handlers/ratelimit.go`; `cmd/server/main.go` |
| Per-client rate limit | 10 rps (burst 20, 2×), keyed by IP | Token bucket per client IP, `RATE_LIMIT_PER_CLIENT` | `handlers/ratelimit.go` |
| Client-IP derivation | `X-Client-IP` → first `X-Forwarded-For` hop → `RemoteAddr` | `extractClientIP` | `handlers/ratelimit.go` |
| Stale client eviction | TTL 30 min, cleanup every 10 min | Bounded per-client map memory | `handlers/ratelimit.go` |
| Request body limit | 1 MB | `http.MaxBytesReader` | `handlers/middleware.go` (`DefaultMaxRequestBodySize`) |
| JSON-RPC batch limit | 100 | `checkBatchSize` → 400 Bad Request | `handlers/middleware.go` (`MaxBatchSize`) |
| Token length limit | 512 B | `TokenMiddleware` → 401 | `handlers/middleware.go` (`MaxTokenLength`) |
| Response body limit | 100 MB (streaming) | resty `SetResponseBodyLimit` | `infrastructure/paperless/client.go` |
| Main server timeouts | ReadHeader 30 s, Read 60 s, Write `WRITE_TIMEOUT` (default 300 s), Idle 120 s | `http.Server` | `cmd/server/main.go` (`buildServers`); `config/config.go` |
| Metrics server timeouts | ReadHeader 10 s, Write 30 s, Idle 60 s | `http.Server` | `cmd/server/main.go` (`buildServers`) |
| Outbound connection pool | MaxIdleConns 100, IdleConnTimeout 90 s | Shared `http.Transport` | `cmd/server/main.go` (`newSharedHTTPClient`) |

**Amplification control (A→B→C):** the combination of batch ≤ 100, per-request rate limiting, and the 100 MB streaming response cap bounds the worst-case amplification ratio of one MCP request into many upstream calls / large upstream reads (threat model T7/T6). The per-client limiter bounds the concurrency a single IP can drive, and stale-entry eviction keeps the per-client map bounded under many unique IPs.

## Error Handling

Errors occur at two distinct levels:

### HTTP Level (Middleware)

These errors are returned directly as HTTP status codes before the request reaches any tool handler:

| Status | Cause | Source |
|--------|-------|--------|
| **429 Too Many Requests** | Request frequency exceeds rate limit | `RateLimitMiddleware` |
| **401 Unauthorized** | Missing or malformed `Authorization` header | `TokenMiddleware` |
| **401 Unauthorized** | Token exceeds maximum length (512 bytes) | `TokenMiddleware` |
| **401 Unauthorized** | Token not found in request context | `injectClientMiddleware` |
| **400 Bad Request** | Batch JSON-RPC request exceeds maximum size (100) | `LoggingMiddleware` |

### MCP Level (Tool Handlers)

These errors are returned as `isError: true` in the MCP response (HTTP 200 with an error payload). The Paperless-ngx API response determines the error content:

| Scenario | MCP Error | Cause |
|----------|-----------|-------|
| Resource not found | `isError: true` | Paperless-ngx returns 404 (e.g. document ID does not exist) |
| Paperless-ngx unavailable | `isError: true` | Network error or Paperless-ngx returns 5xx |
| Invalid token | `isError: true` | Paperless-ngx returns 401 (token rejected by backend) |
| Invalid input parameters | `isError: true` | Parameter validation fails in the tool handler |

Authentication and authorization are handled entirely by the Paperless-ngx backend. Invalid tokens are rejected at the Paperless-ngx API level, not by this MCP server.

## Security Considerations

- The server does **not** store or cache tokens.
- The server must be deployed behind TLS in production.
- The `Authorization` header is read-only; it never appears in logs or error messages. The `LoggingMiddleware` explicitly avoids logging header content — only the MCP method name, timing, body sizes, and HTTP status code are recorded.
- Token length is enforced at 512 bytes maximum in `TokenMiddleware` to prevent DoS via oversized headers.
- HTTP redirects are disabled (`CheckRedirect: http.ErrUseLastResponse`) — the token cannot be forwarded to an external URL via a 302 response from Paperless-ngx.
- Response bodies from Paperless-ngx are capped at 100 MB *while being streamed*: `doRequest` sets `SetResponseBodyLimit(maxResponseBodySize+1)`, so resty stops reading at the cap and the client rejects an oversized body before it is fully buffered — prevents memory-exhaustion DoS (T6).
- Global (100 rps) and per-client (10 rps) rate limiting via `RateLimitMiddleware` — configurable via environment variables.
- Batch JSON-RPC requests are limited to 100 items per batch to prevent amplification attacks.
- All log strings are sanitized via `handlers.SanitizeLog` — control characters (0x00-0x1f, 0x7f) are stripped to prevent log injection.
- No user management or session persistence is implemented — delegate to the MCP client layer.
- **Prometheus metrics** are exposed on a separate HTTP server (default `:8081`) with no built-in authentication. The metrics endpoint must be firewalled or bound to `127.0.0.1` in production environments. Tool name labels in metrics are hardcoded at handler registration time (`WrapToolHandler`), preventing cardinality injection from user-supplied request bodies.

### Static-analysis findings: fix, don't suppress

Findings produced by static analysis must be **fixed, not suppressed**:

- **gosec / golangci-lint** — security-relevant findings from the lint pipeline (`.golangci.yml` with `gosec` enabled) must be resolved by fixing the underlying code.
- **govulncheck** — known vulnerabilities in the dependency graph must be resolved by upgrading to a patched version of the affected module.
- **go-arch-lint** — architecture violations (`go-arch-lint`) must be resolved by moving/reworking the offending code to respect the declared package boundaries.

A targeted `//nolint:<linter>` directive is permitted only when it addresses a deliberate, documented exception, and it **must** carry an inline justification explaining why the suppression is safe and required. Unjustified suppressions, blanket file/package-level disables, and suppressing a finding simply to silence CI are not allowed.

Suppressing a finding instead of fixing it should be treated as a defect and called out in code review.

### Domain security audit (S14)

This section is the **domain-specific security audit (S14)** for `mcp-paperless-ngx`, produced by the `security` agent per `security-audit.md`. It layers concrete, domain-specific posture on top of the generic baseline (S01–S06, S11–S14) without weakening, redefining, or renumbering it, and without duplicating the generic statements above.

#### Trust boundaries

The system has three trust zones separated by two boundaries:

| Zone | Description | Trusted? |
|------|-------------|----------|
| **A — MCP client / model host** | AI assistant behind a reverse proxy; holds the user's Paperless-ngx API token. | Semi-trusted (per-user) |
| **B — mcp-paperless-ngx process** | Stateless Go server; transparent token relay, never inspects or validates the token. | Trusted (deployment) |
| **C — Paperless-ngx (upstream)** | External document store: documents, OCR text, metadata. | Semi-trusted (external) |

- **Boundary A→B:** the `Authorization` header (Bearer/Token token) plus JSON-RPC bodies (search filters, IDs). **Authentication/authorization does NOT live here** — this boundary enforces only syntactic constraints (token ≤ 512 B, body ≤ 1 MB, batch ≤ 100).
- **Boundary B→C:** outbound GET requests to `PAPERLESS_URL` carrying the token as `Authorization: Token <tok>`. **This is where authentication and authorization are enforced** (by Paperless-ngx). Upstream responses are treated as **untrusted** data.

Realistic attackers: a malicious or compromised MCP client (holding a valid or stolen token), a network attacker on A→B if TLS is absent (mitigated at the reverse proxy, S01), and a compromised/malicious Paperless-ngx response on B→C.

#### Domain threat model

| # | Threat | Boundary | Impact | Mitigated? |
|---|--------|----------|--------|------------|
| T1 | Token theft / relay to wrong principal | A→B, B→C | Full impersonation of a user; read all documents | **Partially.** Token never logged or stored; forwarded only to the configured `PAPERLESS_URL`; redirects disabled (no 302 forwarding). Relay is transparent by design — the server cannot distinguish principals. |
| T2 | Token leakage in logs / errors / metrics | A→B | Credential disclosure | **Mitigated.** `Authorization` never logged; token held only in request context; upstream error `detail` truncated to 512 B. |
| T3 | Log injection via client-controlled headers/body | A→B | Forged log lines, log poisoning | **Mitigated.** All log fields sanitized via `SanitizeLog` (strips 0x00–0x08, 0x0b–0x1f, 0x7f). |
| T4 | Log injection / content leak via OCR content or names | B→C | Upstream content reflected into logs | **Partially.** Tool-call **arguments** (search filters) are logged at debug level — a search `query` term can be sensitive; response bodies are never logged (only sizes). |
| T5 | DoS via oversized body / token / batch | A→B | Resource exhaustion | **Mitigated.** body ≤ 1 MB (`MaxBytesReader`), token ≤ 512 B, batch ≤ 100. |
| T6 | DoS via oversized upstream response (large OCR) | B→C | Memory exhaustion | **Mitigated.** `doRequest` sets `SetResponseBodyLimit(maxResponseBodySize+1)`: resty truncates reads at the cap while the body is streamed, so an oversized body is rejected before being fully buffered. |
| T7 | Amplification (one request → many upstream calls) | A→B→C | Upstream flooding | **Mitigated.** Batch ≤ 100; global + per-client rate limits. |
| T8 | Rate-limit bypass via spoofed `X-Forwarded-For`/`X-Client-IP` | A→B | Evade per-client throttling | **Partially.** Per-client key is the first XFF / X-Client-IP when present; reliable only if a trusted reverse proxy overwrites these headers. |
| T9 | Metric cardinality / label injection | A→B | Metrics DoS / pollution | **Mitigated.** Tool-name labels hardcoded at registration (`WrapToolHandler`); no user-controlled label values. |
| T10 | Unauthenticated metrics disclosure | A→B | Info disclosure (request rates, tool usage) | **Mitigated by deployment only.** `/metrics` on `:8081` has no auth — must be firewalled or loopback-bound. |
| T11 | SSRF via `PAPERLESS_URL` | B→C | Fetch internal endpoints | **Low risk.** URL is env-config, not user input; request paths are server-side constants. Risk limited to misconfiguration. |
| T12 | Path traversal via IDs | B→C | Access foreign resources | **Not applicable.** Paths are server-side constants (`/api/documents/{int}/`); integer IDs cannot traverse. |
| T13 | Sensitive document content returned to caller | B→C | Confidentiality of OCR/metadata | **By design (authorized).** Paperless-ngx enforces authz per token; the server is a read-only relay. Risk is delegated to Paperless-ngx access control. |

#### Data sensitivity classification & C-I-A requirements

| Data class | Sensitivity | Confidentiality | Integrity | Availability |
|------------|-------------|-----------------|-----------|--------------|
| Paperless-ngx API tokens | **Secret** | Must never be logged, stored, or emitted (S02/L05). Held only in request context. | Not modified by the server (transparent relay). | — |
| Documents / OCR content | **Restricted** | Returned only to the authenticated caller; never logged (only sizes). Access control delegated to Paperless-ngx. | Server does not mutate; all tools read-only (no integrity risk). | Subject to the 100 MB response bound (see discrepancy) and upstream availability. |
| Metadata (titles, tags, correspondents, dates) | **Restricted** | Same as documents. | Read-only. | — |
| Search queries & filter arguments | **Restricted** | Logged at debug level (L8) — search terms can be sensitive; sanitized against log injection. | Read-only. | — |
| Metrics (request counts, durations) | **Low/operational** | Exposed unauthenticated on `:8081`; must be network-isolated. | Tool-name labels are hardcoded (no injection). | Metrics availability must not be DoS-able by label injection (mitigated). |

No data is persisted or encrypted at rest by this server (stateless, X04 not applicable); nothing is written to disk. There are **no destructive or mutating operations** (all tools are `readOnlyHint: true`), so HITL (S12) and data-level idempotency (X02) are not required for this domain.

#### S02 annotation-based redaction — deliberate deviation (documented)

mcp-paperless-ngx does **not** implement annotation-based redaction (a typed `Token` value carrying `secret:true` metadata and a shared `Redact()` helper). This is a deliberate deviation from the generic S02 baseline, with the following justification:

- The Paperless-ngx API token is the only secret value the server handles. It is held in the request context as a plain `string` under an unexported, package-private context key (`paperlessClientKey{}`), which already provides type safety: no other package can read or collide with the key.
- The token is **never logged, stored, emitted, or reflected into errors or metrics**: `Authorization` is consumed only by `TokenMiddleware`, relayed verbatim to `PAPERLESS_URL`, and excluded from every log line (L05/T1/T2). Response bodies and error `detail` are truncated and never contain the token.
- Because no secret field ever reaches a serialization/log path, a redaction helper would have nothing to redact; adding one (and a typed token) would add ceremony and tests without changing any observable security property.

**Guarded invariant (regression check):** if a future change ever causes the token (or any value derived from it) to be logged, stored, or emitted, that change must first introduce annotation-based redaction (typed secret type + `Redact()` helper) and a test asserting the redacted form is what reaches the sink. Until then, the plain-string approach is retained.

#### Response-limit discrepancy (document ↔ code) — RESOLVED

An earlier version of `infrastructure/paperless/client.go` (`doRequest`) buffered the **entire** upstream body via `resp.Bytes()` and only then performed a post-hoc check `len(body) > maxResponseBodySize`, leaving T6 only partially mitigated. **Remediation (MUST) applied:** `doRequest` now sets `SetResponseBodyLimit(maxResponseBodySize + 1)` on the resty request, so resty wraps the body in a streaming `limitReadCloser` that truncates reads at the cap *during* the read (and the cap applies to the decompressed size, guarding against gzip bombs). The existing `int64(len(body)) > limit` check rejects the truncation case deterministically. T6 is now mitigated: an oversized upstream body is never fully buffered before being rejected. The SPEC statements above and the middleware comment now match the code.

#### Domain-specific attack vectors

1. **Credential relay to a wrong principal (T1)** — the server cannot distinguish users; it forwards whatever token it receives. **Requirement:** deploy behind TLS (S01) so tokens are not exposed in transit; ensure `PAPERLESS_URL` points only at the trusted Paperless-ngx host; keep redirects disabled (already done). *Hardens S01/S16.*
2. **Rate-limit bypass via spoofed proxy headers (T8)** — the per-client throttle keys on the first `X-Forwarded-For` hop, which is client-spoofable unless the reverse proxy overwrites it. **Requirement:** at the reverse proxy, always overwrite `X-Client-IP`/`X-Forwarded-For` (never trust client-supplied values); do not bind rate limiting to spoofable headers in untrusted deployments. *New domain requirement.*
3. **Upstream content reflected into logs (T4)** — search-query arguments are logged at debug level; OCR/content bodies are not. **Requirement:** keep logging of tool arguments gated behind debug level and treat search terms as potentially sensitive; never log response bodies. *Hardens S02/L05.*
4. **Metrics exposure (T10)** — unauthenticated `/metrics`. **Requirement:** bind `PROMETHEUS_METRICS_ADDR` to `127.0.0.1` or firewall the port in production. *Hardens S10/S16.*
5. **Oversized upstream response (T6)** — **addressed**: `doRequest` enforces a streaming read cap via `SetResponseBodyLimit(maxResponseBodySize+1)` (applied to the decompressed size), so an oversized body is rejected before being fully buffered. *New domain requirement (hardening of the existing DoS posture) — implemented.*
6. **Sensitive search-term disclosure via query-string URL** — search filters are sent to Paperless-ngx in the URL query string. **Requirement:** ensure the B→C hop is HTTPS and the reverse proxy/Paperless-ngx does not log full query strings. *New domain requirement.*

#### Auditor checklist (S14)

- [x] Trust zones and boundaries enumerated and documented (Trust boundaries table).
- [x] A concrete threat model for this domain recorded (Domain threat model, T1–T13).
- [x] Every data class the server touches classified, with C-I-A requirements.
- [x] Domain-specific attack vectors identified beyond the generic baseline.
- [x] Each vector mapped to a concrete requirement (hardened S-code or new).
- [x] Sensitive data redaction (S02) and no-secrets-in-logs (L05) confirmed: tokens never logged; error details truncated; search args only at debug.
- [x] Destructive/irreversible operations flagged with HITL (S12): **none exist** (all tools read-only).
- [x] Mutating operations carry data-level idempotency (X02): **n/a** (no mutating operations).
- [x] Filesystem access scoped per S04: **n/a** (no filesystem access).
- [x] The audit is produced by the `security` agent and embedded verbatim (S14).

## Development

### Prerequisites

- Go 1.27+ (see `go.mod` — `go 1.27.5`)
- golangci-lint (for linting)
- goreleaser (highly recommended for building/releasing)
- gremlins (for mutation testing, optional)

### Building

```bash
# Quick build (no extra tools required)
go build -o mcp-paperless-ngx ./cmd/server

# Release build using goreleaser (recommended)
goreleaser build --snapshot --clean
# The binary will be in dist/ (path depends on OS/arch)

# Build and push Docker image
docker buildx build --platform linux/amd64,linux/arm64 \
  -t ghcr.io/teran/mcp-paperless-ngx:latest --push .
```

### Quality gates (CI pipeline)

Every commit on any branch is checked by four workflows:

1. **golangci-lint** — static analysis with `gosec` enabled.
2. **go test** — unit tests with coverage profile.
3. **gremlins unleash** — mutation testing as a **hard gate**: the build fails if test efficacy falls below the configured threshold (see [Mutation testing](#mutation-testing-gremlins)).
4. **Build & release** — goreleaser snapshot builds and Docker image pushes on `master` (`master.yml`), and GitHub Release + Docker image pushes on `v*` tags (`release.yml`).

### Test-driven development (TDD) workflow

Feature work and bug fixes follow a strict **test-first** workflow, executed by two agents in **isolated contexts**:

1. **Tests are written first by the `@qa` agent** — in an isolated context, `@qa` authors the tests that specify the desired behaviour (unit tests and/or integration tests against the Paperless-ngx HTTP API) before any implementation exists. These tests are expected to fail at this stage.
2. **Implementation is written by the `@developer` agent** — in a separate isolated context, `@developer` implements the feature (tool handlers, services, client) to make the tests written by `@qa` pass.
3. **Verification** — the full suite must pass (`go test -count=1 ./...`) and static analysis must be clean (`golangci-lint run ./...`) before the change is considered complete.

Because `@qa` and `@developer` work in isolated contexts, the tests act as the executable specification and the single source of truth for behaviour. `@qa` does not implement, and `@developer` does not author the tests for their own changes. This separation keeps the tests independent of implementation shortcuts and enforces that behaviour is specified before code is written.

### Linting

```bash
golangci-lint run ./...
```

The linter configuration (`.golangci.yml`) enables `gosec` for security-relevant static analysis. All linters pass with zero issues.

### Running tests

```bash
go test -count=1 ./...
```

### Test coverage

```bash
go test -coverprofile=coverage.out -count=1 ./...
go tool cover -func=coverage.out
```

Current coverage by package (measured in CI, updated after each pipeline run; regenerate locally with the `go test -coverprofile` commands above):

| Package                     | Coverage |
|-----------------------------|----------|
| `application`               | 100.0%   |
| `cmd/server`                | 93.4%    |
| `config`                    | 100.0%   |
| `domain`                    | 100.0%   |
| `handlers`                  | 99.2%    |
| `infrastructure/paperless`  | 100.0%   |
| **Total**                   | **98.5%**|

> **Note:** the percentages above are point-in-time values captured from the committed `coverage.out`. They are illustrative, not authoritative. The CI gate is a single global floor of **95%** (`COVERAGE_THRESHOLD=95` in the Makefile / `ci.yml`) applied to the overall `total:` line — not per-package. Actual, current coverage figures are generated by `go test -coverprofile=coverage.out -count=1 ./...` and must be refreshed from the most recent CI coverage artifact — do not treat these numbers as live guarantees.

### Mutation testing (gremlins)

[Mutation testing](https://en.wikipedia.org/wiki/Mutation_testing) evaluates test quality by introducing small changes (mutations) into the source code and checking whether the test suite catches them. The mutation testing workflow runs on every commit:

```bash
# Install gremlins (one-time)
go install github.com/go-gremlins/gremlins/cmd/gremlins@latest

# Run mutation testing across the whole module
gremlins unleash .
```

Gremlins runs as a **hard gate** (no `continue-on-error`): the CI job fails if the **test efficacy** (percent of KILLED mutants over KILLED + LIVED) falls below the configured threshold (currently `--threshold-efficacy=80`). A failing mutation score blocks the merge until the corresponding tests are hardened so the surviving (`LIVED`) mutants are killed.

`--threshold-mcover` (mutation coverage) is set to `80`: the build fails if mutation coverage drops below 80%. Both thresholds are intended to be raised towards 100% as more edge-case tests are added.

### Adding a new tool

1. Define input/output types in `handlers/tools.go`
2. Write the handler factory function in `handlers/tools.go`
3. Register the tool via `RegisterTools()` in `handlers/registration.go`
4. If a new domain entity is needed, define it in `domain/` and add a repository interface
5. If a new service is needed, wire it in `injectClientMiddleware` (`cmd/server/main.go`)

### Dependency Management

Dependencies are updated automatically via [Dependabot](https://docs.github.com/code-security/dependabot) (`.github/dependabot.yml`):
- Go module dependencies — checked weekly
- Docker base images (`alpine:latest` and `scratch` in the multi-stage `Dockerfile`) — checked weekly. Note: the Dockerfile has no Go build stage — it is multi-stage `alpine` + `scratch` and copies a pre-built binary produced by goreleaser, so there is no `golang:*` base image to track.
- GitHub Actions — checked weekly
