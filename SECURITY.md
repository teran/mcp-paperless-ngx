# Security Policy

`mcp-paperless-ngx` is a remote MCP server that relays requests to a
Paperless-ngx document management backend. It is designed to be deployed in
multi-tenant, potentially regulated environments, so security is taken
seriously. This document describes the supported versions, how to report a
vulnerability, and the security properties of the server you should be aware of
when deploying it.

## Supported versions

The project follows semantic versioning. Only the **latest stable release** is
supported with security fixes. Older release lines are not backported.

- Security fixes are released for the current latest release.
- Patches are applied to the dependency graph and shipped as new releases.

If you are running an older version, please upgrade to the latest release to
receive security updates.

## Reporting a vulnerability

**Please do not open a public GitHub issue for security vulnerabilities.**
Vulnerabilities are handled through **responsible, private disclosure** so that
we can prepare and ship a fix before details are made public.

To report a vulnerability:

1. **Privately** report it to the maintainers, describing the issue, the
   affected component and version, and (if possible) a minimal reproduction.
2. Do **not** include real API tokens, credentials, or other secrets in your
   report.
3. Allow a reasonable period for the maintainers to triage and fix the issue
   before any public disclosure.

You can expect an acknowledgement of receipt, a triage assessment, and — once a
fix is ready — coordinated disclosure and credit where appropriate.

## Reporting process expectations

- Reports are acknowledged promptly.
- We will keep you informed of progress and the expected fix timeline.
- Please refrain from disclosing the issue publicly until a fix is released or
  the maintainers agree the issue is not security-relevant.

## Deployment security notes

These properties are documented in the SPEC ["Security
Considerations"](SPEC.md#security-considerations) section and are important to
understand before deploying:

### Token handling

- The server **does not store or cache tokens**. The Paperless-ngx API token is
  read from the `Authorization` header of each request and relayed transparently
  to Paperless-ngx; it lives only for the duration of the request.
- The server **never validates tokens** — authentication and authorization are
  delegated entirely to the Paperless-ngx backend.
- The `Authorization` header is **never logged** or included in error messages.
- Token length is capped at **512 bytes** to prevent DoS via oversized headers.

### Transport security

- The server **must be deployed behind TLS** in production. There is **no
  in-app TLS** — terminate TLS at a reverse proxy / load balancer in front of
  the server. Never expose it over plain HTTP on an untrusted network.

### Metrics endpoint

- Prometheus metrics are exposed on a **separate HTTP server** (default
  `:8081`, configurable via `PROMETHEUS_METRICS_ADDR`).
- The metrics endpoint is **unauthenticated**. In production it must be
  firewalled or **bound to `127.0.0.1`** so it is not reachable from the public
  network.

### Resource-exhaustion protections

- **Rate limiting** — global (default 100 rps) and per-client (default 10 rps)
  token-bucket limits via `RateLimitMiddleware`; configurable via
  `RATE_LIMIT_GLOBAL` and `RATE_LIMIT_PER_CLIENT`.
- **Body limit** — request bodies limited to **1 MB**.
- **Batch limit** — JSON-RPC batches limited to **100** items to prevent
  amplification attacks.
- **Redirects disabled** — `CheckRedirect: http.ErrUseLastResponse` prevents
  credential forwarding via redirects.
- **Response size limited** — responses from Paperless-ngx are capped at
  **100 MB** to prevent memory exhaustion from oversized OCR text.
- **Log sanitization** — all log strings are stripped of control characters to
  prevent log injection.

### Recommended production posture

For defence-in-depth, deploy the container with:

```bash
docker run --read-only --cap-drop=ALL --user 65534 ... \
  ghcr.io/teran/mcp-paperless-ngx:latest
```

## Dependency and vulnerability policy

- **Dependabot** keeps Go module dependencies, Docker base images, and GitHub
  Actions up to date (weekly).
- **govulncheck** runs as part of the lint pipeline. Known vulnerabilities in
  the dependency graph must be resolved by **upgrading to a patched version** of
  the affected module — findings are fixed, **not suppressed**.
- **gosec** and **go-arch-lint** findings are likewise fixed, not suppressed. A
  targeted `//nolint` directive is permitted only for a deliberate, documented
  exception with an inline justification; blanket suppressions are not allowed.
