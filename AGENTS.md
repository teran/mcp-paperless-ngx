# AGENTS.md — Agent Documentation

## Overview

This document describes the agents/assistants involved in the development and operation of `mcp-paperless-ngx`. Each agent has a specific role, scope of responsibility, and set of tools available.

## Agent Roles

### User Agent
- **Role**: End-user interacting via an MCP-compatible AI assistant (e.g., Claude, Copilot).
- **Scope**: Sends natural-language queries that get translated into MCP tool calls.
- **No direct access** to Paperless-ngx API.

### MCP Server (`mcp-paperless-ngx`)
- **Role**: Mediator between the AI assistant and Paperless-ngx.
- **Scope**: Translates MCP tool invocations into Paperless-ngx REST API calls.
- **Responsible for**: Transparent token relay, request routing, response formatting.
- **Does not validate tokens** — authentication and authorization are delegated entirely to the Paperless-ngx backend.

### Paperless-ngx
- **Role**: Document management backend.
- **Scope**: Stores, indexes, and retrieves documents.
- **API**: REST JSON API under `/api/`.

## Package Layout

| Package / File                              | Purpose                                         |
|---------------------------------------------|-------------------------------------------------|
| `cmd/server/main.go`                        | Entrypoint, HTTP server, middleware wiring      |
| `config/config.go`                          | Configuration loading (`envconfig` + ozzo-validation) |
| `handlers/middleware.go`                    | Token extraction, body limit, logging, batch validation middleware |
| `handlers/ratelimit.go`                     | Rate limiting middleware (global + per-client)  |
| `handlers/metrics.go`                       | Prometheus metrics collectors + middleware + `WrapToolHandler` |
| `handlers/tools.go`                         | MCP tool handler factories + I/O types          |
| `handlers/registration.go`                  | Tool registration via `RegisterTools()`         |
| `application/service.go`                    | Business logic / use case layer                 |
| `domain/`                                   | Domain models + repository interfaces (ports)   |
| `infrastructure/paperless/client.go`        | Paperless-ngx HTTP API client (adapters)        |
| `infrastructure/paperless/models.go`        | JSON wire models + `toDomain()` conversion      |

## Tool-to-Agent Mapping

| MCP Tool                  | Agent Role                   | Paperless-ngx Endpoint                     |
|---------------------------|------------------------------|--------------------------------------------|
| `search_documents`        | MCP Server                   | `GET /api/documents/`                      |
| `get_document_content`    | MCP Server                   | `GET /api/documents/{id}/`                 |
| `search_correspondents`   | MCP Server                   | `GET /api/correspondents/`                 |
| `get_documents_by_correspondent` | MCP Server            | `GET /api/documents/?correspondent__id=`   |
| `list_tags`               | MCP Server                   | `GET /api/tags/`                           |
| `get_documents_by_tag`    | MCP Server                   | `GET /api/documents/?tags__id__all=`       |
| `fulltext_search`         | MCP Server                   | `GET /api/documents/?query=`               |

## Metrics

The server exposes Prometheus metrics on a separate HTTP server (default port `:8081`, configurable via `PROMETHEUS_METRICS_ADDR`):

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `mcp_tool_requests_total` | Counter | `{tool, status_class}` | Per-tool request count (tool names are hardcoded at registration) |
| `mcp_tool_duration_seconds` | Histogram | `{tool}` | Per-tool request duration (DefBuckets: .005–10s) |
| `mcp_active_requests` | Gauge | — | Current in-flight MCP requests |
| `go_*` (goroutines, memstats, GC, etc.) | Various | — | Go runtime metrics via `collectors.NewGoCollector()` |

## CI Pipeline

Every commit on any branch is checked by four workflows:

1. **golangci-lint** — static analysis with `gosec` enabled.
2. **go test** — unit tests with coverage profile (uploaded as artifact).
3. **gremlins unleash** — mutation testing across the whole module (`gremlins unleash .`). Runs as a **hard gate** (no `continue-on-error`): the job fails if test efficacy drops below `--threshold-efficacy=80` (currently), blocking the PR until surviving (`LIVED`) mutants are killed by improved tests.
4. **build & release** — goreleaser snapshot builds and Docker image pushes on `master`, and GitHub Release + Docker image pushes on `v*` tags.

Workflow files:
- `.github/workflows/ci.yml` — lint + test + coverage upload
- `.github/workflows/gremlins.yml` — mutation testing
- `.github/workflows/master.yml` — build + Docker image push on `master`
- `.github/workflows/release.yml` — GitHub Release + Docker image push on `v*` tags

## Development Agents

When building or modifying this server, the following specialized agents may be involved:

| Agent       | Responsible For                                    |
|-------------|----------------------------------------------------|
| `architect` | High-level design decisions, system boundaries     |
| `developer` | Writing Go code, implementing tools and client     |
| `qa`        | Writing tests, verifying correctness               |
| `security`  | Reviewing auth flow, token handling, CVE scanning  |
| `code-review` | Reviewing merge requests before deployment      |
| `devops`    | CI/CD pipelines, Docker image, deployment, mutation testing |

### TDD workflow & isolated contexts

Feature work and bug fixes follow a strict **test-first (TDD)** workflow using isolated agent contexts:

1. **`@qa`** writes the tests first, **in an isolated context** — it specifies the desired behaviour before any implementation exists. Tests are expected to fail at this stage.
2. **`@developer`** writes the implementation, **in a separate isolated context** — it implements the feature to make `@qa`'s tests pass.
3. **Verification** — the full suite must pass (`go test -count=1 ./...`) and static analysis must be clean (`golangci-lint run ./...`) before a change is complete.

`@qa` never implements and `@developer` never authors tests for their own changes. The isolated contexts keep the tests an independent, executable specification and prevent `@developer` from bypassing them. See the "Test-driven development (TDD) workflow" section of `SPEC.md`.

## Conflict Resolution

If multiple agents provide contradictory recommendations:

1. **Security first** — any recommendation that weakens the auth boundary is rejected.
2. **SPEC compliance** — the choice that best matches SPEC.md wins.
3. **Simplicity** — prefer the solution with fewer moving parts.
4. **Go idioms** — prefer standard library over external dependencies.

The final decision is recorded in the project TODO list by the orchestrating agent.
