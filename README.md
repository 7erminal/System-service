# Observability work in progress

## Trace implementation

`system_service/trace` is a **temporary, locally written compatibility shim**, not a source-pinned copy of `go-common/trace`. The shared module was unavailable when this work began. It exposes the requested names `With`, `From`, `Sanitize`, `NewID`, and `Logger`, but its types and signatures cannot be verified against the unavailable shared source. Before deployment, compare the APIs, module Go version (must be <= Go 1.25), semantics and tests with the real module. Replace the shim with a byte-identical, source-pinned copy and record its repository and commit here, or change imports to the real shared module once available. No source version is asserted for the shim.

## Logging and configuration

Logs are JSON lines written to stdout; `LOG_LEVEL` accepts `debug`, `info` (default), `warn`, or `error`. Access records are always emitted. Configure pm2 to capture stdout, install `pm2-logrotate` for rotation, and do not enable pm2's `--time` or `log_date_format` (they prefix JSON lines). The old file path `../logs/system_application.log` was referenced by `main.go`; `Dockerfile` also creates and owns `/logs`, but does not specify that filename. The Dockerfile and CI workflow were not changed.

Beego logs go through an adapter that intentionally suppresses message text and arguments: framework messages may include request data or SQL. They carry empty request IDs because Beego's logging API does not carry context. Application request diagnostics use `trace.Logger(ctx)`. Before main starts, dependency initialization may still write through Beego's default logger; stdout-only JSON across all initialization has not been verified.

`CUSTOMER_INTERNAL_ORIGIN` optionally overrides the exact scheme/host/port allowed to receive tracing headers; otherwise the configured `customerBaseUrl` is the allowlist origin. `CUSTOMER_HTTP_TIMEOUT` is a positive Go duration, default `10s`. Trace headers are removed from requests/redirects to non-allowlisted origins. `INCLUDE_REQUEST_ID_IN_LEGACY_BODY=true` adds `trace_request_id` to instrumented legacy JSON **objects** representing business errors; default is off. Strings and other non-object response bodies cannot accept this field without changing shape. The response header remains authoritative.

Example (IDs are illustrative):

```json
{"time":"2026-11-28T12:00:00Z","level":"INFO","msg":"access","service":"system_service","session_id":"session_123","trace_id":"trace_123","request_id":"request_123","method":"POST","path":"/v1/applications/","route":"/v1/applications/","status":200,"duration_ms":12,"bytes":88,"business_code":"608","outcome":"error"}
```

Concrete URL paths are not logged: `path` and `route` use the router pattern, or `unmatched` when unavailable, to avoid path-parameter PII. Frame-only panic stacks omit panic values and stack arguments. If headers or body were already sent, recovery cannot replace them with a 500 envelope.

## Runtime outbound inventory

- MySQL: `sqlconn` (currently localhost:3306), internal; not HTTP, no tracing headers.
- Customer service: `customerBaseUrl` (currently http://localhost:5083), internal, used by user verification and shop reads; allowlisted origin receives tracing IDs. An override pointing elsewhere must be explicitly allowlisted.
- `imagesBaseUrl` is an external HTTPS URL returned to callers, not an outbound HTTP call in this service. `imagesUploadBaseUrl` is a local filesystem path.
- No cache, queue, or background worker was found in the Go source. Deployment CI also uses an SSH host from environment configuration; this is not a service runtime call.

## Context and remaining paths

Application, application-shop, application-theme, theme, theme-config and currency controller flows now pass request context to model operations. Writes, including their preceding ORM reads, use `context.WithoutCancel`. Existing callers outside those controllers still use the optional context default (`context.Background`); in particular country flows calling currency models are not migrated. Models for actions, billers, countries, operators, permissions, role permissions, roles, services and status remain without request-context propagation. `models/application.go` `GetApplicationById` and `GetApplicationByCode` still use `LoadRelated` for `ApplicationShops`: Beego 2.3.10 ignores context in `LoadRelatedWithCtx`, and no workaround has been introduced. There are no ORM transaction call sites in this repository.

## Logging inventory

Removed all previous `logs.Info`/`logs.Error` calls in `controllers/application.go`, `controllers/theme.go`, `controllers/countries.go`, `controllers/currencies.go`, `controllers/status.go`, and `controllers/functions/userFunc.go`, and `models/currencies.go`. These included bodies, DTOs, user/shop data, query values, raw errors, upload metadata, and ordinary progress messages. Removed update/delete `fmt.Println` calls in every ORM model that contained them (`actions`, `application`, `application_shops`, `application_themes`, `billers`, `countries`, `currencies`, `operator`, `permissions`, `role_permissions`, `roles`, `services`, `status`, `theme`, `theme_configs`). The old main file logger and ORM debug logging were removed. Two safe structured creation events now log generated application/application-shop numeric IDs. Remaining Beego log calls are the sanitized adapter and the startup configuration error in `main.go`; `tests/default_test.go` has a pre-existing Beego log call.

## Known gaps and compatibility risks

- This implementation and tests have **not been built or run**. A syntax-only parser pass is not a Go type check. Review and run the commands below before relying on it.
- Approved error-message change: controllers no longer return raw `err.Error()` strings; operation-specific messages are retained where possible and bare error strings become `Internal server error`. Application/shop association failures also no longer pass through an untrusted customer-service `StatusDesc`; they return `Unable to retrieve shop` while retaining the upstream business code. Response shapes, HTTP statuses and business codes were not intentionally changed. Clients that parse error **message text** must account for these changes. Framework panic pages are disabled and panic responses use a generic message. This source audit and the added regression tests have not been verified by running the service; framework-generated errors and every integration path still need runtime validation.
- Most business DTO constructors mark their numeric code explicitly using `LegacyCode`, with selected plain error paths using `BusinessError`; not every possible response path has been proven covered. In particular `object.go`, some bare-string responses, and failed secondary operations that retain success codes require a complete audit. Business outcome may not reflect these paths. The opt-in ID field only applies where an error was marked and the response is a JSON object.
- Some framework logs lack request IDs because Beego does not supply context to its logger. Dependency initialization before the adapter is installed and all Beego-generated output need verification in a running service.
- Customer HTTP is implemented with the standard library instead of the old Beego v1 `httplib`; although method, headers, parameters and JSON are retained, retry, redirect and timeout differences require integration testing. Redirects strip IDs outside the allowlist. The failure path still panics, but uses a generic panic value.
- CORS headers are intentionally unchanged to preserve the existing preflight response; browser JavaScript cannot read the new response headers cross-origin unless they are exposed in a separately approved CORS change.
- The tests include real Beego router comparisons, but they have not run. Existing `tests/default_test.go` expects `/v1/object`, which is not registered by `routers/router.go`, so the existing suite may already fail.
- `conf/app.conf` contains a tracked database credential. Review and rotate it through your normal secret-management process; it has not been changed here.
- `go.mod` requires Go 1.25; Docker uses Go 1.26.2; the CI workflow specifies Go 1.20 and has tests disabled. Neither CI nor Dockerfile was modified.

## Proposed migration only — do not apply yet

For `application` and `application_shops`, add nullable `observability_request_id VARCHAR(64)`, `trace_id VARCHAR(64)`, and `session_id VARCHAR(64)`. These are observability-only, not primary keys or idempotency keys. No migration file or database change has been applied; writing these values and deciding insert/update semantics require a later approved migration and application change.

Proposed MySQL DDL (not applied):

```sql
ALTER TABLE application
  ADD COLUMN observability_request_id VARCHAR(64) NULL,
  ADD COLUMN trace_id VARCHAR(64) NULL,
  ADD COLUMN session_id VARCHAR(64) NULL;
ALTER TABLE application_shops
  ADD COLUMN observability_request_id VARCHAR(64) NULL,
  ADD COLUMN trace_id VARCHAR(64) NULL,
  ADD COLUMN session_id VARCHAR(64) NULL;
```

## Local verification

With a Go 1.25+ toolchain and dependencies available, run:

```sh
gofmt -w main.go api/client.go api/client_test.go controllers models observability trace
go test ./trace ./observability ./api ./controllers
go test ./...
go build ./...
```

Also run integration tests against MySQL and a customer-service stub, including cancellation during reads and writes, cross-origin redirects, and the gateway's legacy response parsers. Check startup and pm2 output for any non-JSON lines or sensitive data. No tests were run in the sandbox because no Go toolchain is installed.
