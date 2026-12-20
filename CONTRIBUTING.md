# Contributing to mcp-paperless-ngx

Thank you for your interest in contributing to `mcp-paperless-ngx`! This guide
explains the project's development workflow, quality gates, and how to add new
functionality. Please read [SPEC.md](SPEC.md) and [AGENTS.md](AGENTS.md) as well —
they contain the authoritative architecture and process documentation.

> ⚠️ **AI-generated codebase.** This repository — including all source code,
> documentation, and configuration — is largely AI-generated. Please review code
> carefully and apply the same scrutiny you would to any upstream dependency.

## Table of contents

- [Prerequisites](#prerequisites)
- [Building](#building)
- [Testing](#testing)
- [Linting](#linting)
- [Mutation testing (gremlins)](#mutation-testing-gremlins)
- [End-to-end (e2e) tests](#end-to-end-e2e-tests)
- [The TDD workflow](#the-tdd-workflow)
- [Quality gates](#quality-gates)
- [Adding a new MCP tool](#adding-a-new-mcp-tool)
- [Conformance review](#conformance-review)
- [Branch & pull request workflow](#branch--pull-request-workflow)

## Prerequisites

- **Go 1.27+** — the version is pinned in [`go.mod`](go.mod) (`go 1.27.5`). Use
  the matching toolchain.
- **[golangci-lint](https://golangci-lint.run/)** — for static analysis.
- **[goreleaser](https://goreleaser.com/)** — recommended for building/releasing.
- **[gremlins](https://github.com/go-gremlins/gremlins)** — for mutation testing
  (run by CI; useful locally before pushing).
- **Docker** — required for the e2e test suite (`make e2e`).

## Building

```bash
# Quick build (no extra tools required)
go build -o mcp-paperless-ngx ./cmd/server

# Release build using goreleaser (recommended)
goreleaser build --snapshot --clean
# Binaries are written to dist/ (path depends on OS/arch)

# Build a multi-arch Docker image
docker buildx build --platform linux/amd64,linux/arm64 \
  -t ghcr.io/teran/mcp-paperless-ngx:latest --push .
```

The Makefile exposes the canonical build interface used by CI:

```bash
make build        # goreleaser build --snapshot --clean
make container-image   # build the Docker image from the dist/ artifacts
make container-image push=true   # ...and push it
```

## Testing

```bash
# Unit tests with -race and the coverage gate (>= 95%)
make test

# Equivalent raw command (without the coverage gate)
go test -count=1 ./...
```

> **Important:** the coverage gate is **hard**. `make test` fails if total
> coverage drops below `COVERAGE_THRESHOLD` (default `95`, see `Makefile`). Keep
> new code covered.

## Linting

```bash
make lint
```

`make lint` runs the full set of static-analysis tools:

```bash
golangci-lint run --config .golangci.yml ./...   # incl. gosec
govulncheck ./...
go-arch-lint check
gosec -quiet ./...
```

Findings from any of these tools must be **fixed, not suppressed** — see
[Conformance review](#conformance-review).

## Mutation testing (gremlins)

[Mutation testing](https://en.wikipedia.org/wiki/Mutation_testing) evaluates the
quality of the test suite by introducing small changes (mutants) into the source
and checking whether the tests catch them.

```bash
# Install gremlins (one-time)
go install github.com/go-gremlins/gremlins/cmd/gremlins@latest

# Run mutation testing across the whole module
make mutation
# or directly:
gremlins unleash . --threshold-efficacy=80 --threshold-mcover=80
```

Gremlins is a **hard gate** (no `continue-on-error` in CI): the build fails if
test efficacy falls below `80` or mutation coverage (`mcover`) below `80`. A
failing score blocks the merge until the surviving (`LIVED`) mutants are killed
by improved tests.

## End-to-end (e2e) tests

```bash
make e2e
```

The e2e suite runs against a real Paperless-ngx container via the
`go-docker-testsuite` harness and requires a running Docker daemon. Files carry a
`//go:build e2e` tag, so they are excluded from the regular `make test` run.

## The TDD workflow

This project follows a strict **test-first (TDD)** workflow executed by two
agents in **isolated contexts**. This is not a suggestion — it is the project's
process, and it applies to every feature or bug fix:

1. **`@qa` writes the tests first**, in an isolated context. The tests specify
   the desired behaviour before any implementation exists and are expected to
   fail at this stage.
2. **`@developer` writes the implementation**, in a separate isolated context,
   to make `@qa`'s tests pass.
3. **Verification** — the full suite must pass (`go test -count=1 ./...`) and
   static analysis must be clean (`golangci-lint run ./...`) before a change is
   considered complete.

`@qa` **never implements**, and `@developer` **never authors tests for their own
changes**. Keeping the contexts isolated ensures the tests are an independent,
executable specification and prevents the implementation from bypassing them.

## Quality gates

Every commit on any branch is checked by three CI workflows (see
`.github/workflows/`):

| Gate | Tool | Requirement |
|------|------|-------------|
| Lint | golangci-lint (+ gosec) | zero findings |
| Test | go test | coverage **>= 95%** |
| Mutation | gremlins unleash | efficacy **>= 80**, mcover **>= 80** (hard gate) |

Static-analysis findings — gosec, govulncheck, go-arch-lint — are fixed, never
suppressed. Dependencies are kept patched via Dependabot and `govulncheck`; see
[SECURITY.md](SECURITY.md).

## Adding a new MCP tool

To add a new tool to the server, follow the steps in the SPEC "Adding a new
tool" section:

1. Define the input/output types in `handlers/tools.go`.
2. Write the handler factory function in `handlers/tools.go`.
3. Register the tool via `RegisterTools()` in `handlers/registration.go`.
4. If a new domain entity is needed, define it in `domain/` and add a repository
   interface.
5. If a new service is needed, wire it in `injectClientMiddleware`
   (`cmd/server/main.go`).
6. Document the new tool in [SPEC.md](SPEC.md).

Remember: write the tests for the new tool first (`@qa`), then implement it
(`@developer`).

## Conformance review

If your change touches package boundaries or the overall architecture, run the
architecture conformance check:

```bash
go-arch-lint check
```

Architecture violations reported by `go-arch-lint` must be resolved by moving or
reworking the offending code to respect the declared package boundaries —
**not** by suppressing the finding.

## Branch & pull request workflow

- Work on a **feature branch** (e.g. `docs/community-files`, `feat/new-tool`),
  not directly on `master`.
- Keep changes **focused**: one logical change per pull request.
- Run the local gates before pushing: `make lint`, `make test`, and — if
  feasible — `make mutation`.
- Ensure **CI passes** (lint, test, gremlins) before requesting a merge.

## License

By contributing you agree that your contributions are licensed under the
[Apache License 2.0](LICENSE), consistent with the rest of the project.
