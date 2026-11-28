# System service tracing handoff

## Scope and compatibility

- Service name: `system_service` (matches `conf/app.conf`'s appname).
- Uses the immutable gateway `github.com/msys/go-common/trace` copy; provenance,
  SHA-256 pins, verified API, and upstream test caveat are in
  [`third_party/go-common/README.md`](../third_party/go-common/README.md).
- **All existing response construction is unchanged.** No legacy DTO field,
  error string, empty object, framework error renderer, business status code,
  HTTP status, or success body is wrapped/re-marshaled by tracing. In particular,
  legacy failures that use HTTP 200 or 301 still do so. `X-Request-Id` is the
  correlation source of truth. No legacy body opt-in flag was needed or added;
  the reserved future name is `INCLUDE_REQUEST_ID_IN_LEGACY_BODY`, default off,
  and its field would be `trace_request_id`, only with separate approval.
- Only unexpected panics and calls to the new `observability.RespondError`
  helper use `{"error":{"code","message","request_id"}}`. The panic code is
  `internal_error`, HTTP 500, message `Internal server error`. Beego's normal
  `ErrAbort` and registered numeric `Abort` renderers remain normal flow.
- No schema changes, ORM fields, indexes, keys, retries, transactions, or
  idempotency behavior are introduced. Existing nontransactional branch deletion
  remains nontransactional. No production DB/schema/log access was performed.
- Code paths that panic after headers/body/flush are committed keep those bytes
  and status; they still produce one panic event and one access event. Rewriting
  a committed response to JSON 500 is not possible. Recovery covers the request
  goroutine, not arbitrary future goroutines; no jobs/consumers exist here.
- Existing `GetUserDetails` failure handling can dereference a nil HTTP response;
  this pre-existing failure is now safely recovered with the panic envelope,
  rather than exposing a development stack. Business error behavior was not
  redesigned to hide or otherwise change that legacy defect.

## Request lifecycle, logging, and privacy

`internal/observability/http.go` registers the idempotent initializer as the first
`BeforeRouter` filter, before CORS. An outer Beego filter chain initializes the
same context early enough to cover static files, bad methods, body rejections,
preflight and other early responses. Valid inbound IDs are preserved exactly:
8–64 ASCII letters/digits/underscore/hyphen. Invalid, repeated, empty, comma-joined,
whitespace, and control-character values are discarded without logging them.
Request ID is generated only inbound when absent/invalid; trace falls back to
that ID; absent/invalid session remains empty. Response headers expose request
and trace IDs; CORS exposes them to allowed browser origins as well.

The outer chain counts bytes actually written and records the final committed
HTTP status, method, safe path, matched Beego route, and monotonic duration in a
deferred access event, including panics and early responses. Unmatched/static/
pre-router paths are logged as `/_unmatched`; registered numeric path IDs are
retained and other parameter values are redacted. Query strings, unknown path
segments, invalid methods, remote IP, user agent, request/response headers,
cookies, Authorization, and request/response bodies are not logged. The shared
access record's optional fields are left empty/zero, not populated with request
data. `HEAD` bytes are the bytes handed to the response writer, as with normal
HTTP handler instrumentation; on a real server the HTTP layer may suppress its
wire body.

Logging is JSON to **stdout only**; no application log files are opened. Default
level is info. `LOG_LEVEL` overrides `log_level` in config; accepted levels are
`debug`, `info`, `warn`, `error` (invalid/empty falls back to info). Access events
are mandatory at **every** configured level, even error. Request application
logs carry the three IDs through the shared `Logger`; context-free startup,
framework, standard-library, and driver events carry empty ID fields, never a
global/current-request ID. Business mutation logs use typed numeric IDs such as
`branch_id`/`currency_id` with the same tracing fields. User-row events omit user
IDs entirely. IDs are not used in auth, routing, DB keys, or cache keys.

Explicit Beego access logging is disabled. Beego's separate dev-mode debug
request output is suppressed at its logger boundary (without changing runmode).
The safe adapter drops debug/info framework messages and replaces warnings/errors
with a fixed event and numeric level. Standard-library and ORM diagnostic writers
and the MySQL driver's logger similarly emit fixed messages, never raw arguments.
This deliberately sacrifices third-party error detail: raw SQL/driver errors and
URLs may contain secrets. Normal application operation/failure events retain
context at their explicit call sites. SQL debug is disabled; its separate writer
is sanitized too. Framework messages without context cannot safely be attributed
to a specific request. Pre-main Beego configuration parse failures/Go runtime
fatal errors are outside the initialized application logger boundary.

Panic logging never invokes the panic value's `String`/`Error` method and never
uses `debug.Stack` (which can include argument values). It records stack
function/file/line frames only. No stack reaches clients. The upstream `Recover`
helper is preserved but not used because it violates this policy.

## Context propagation

All **51 SQL model functions** now take `context.Context` explicitly, and all
repository controller call sites pass `c.Ctx.Request.Context()`:

- Reads: original request context + 5-second timeout, terminal ORM operations
  use `OneWithCtx`, `AllWithCtx`, or `ReadWithCtx` (not the deprecated/no-op
  `QueryTableWithCtx`).
- Writes: `context.WithoutCancel(requestCtx)` + fresh 10-second timeout for
  `InsertWithCtx`, `UpdateWithCtx`, and `DeleteWithCtx`. Values/IDs survive caller
  cancellation and deadlines. Every derived timeout is canceled by its owner.
- Update/delete existence checks stay cancellable reads on the original request
  context; only the mutation is detached. A canceled/failed prerequisite read
  does not authorize/proceed to a write. Subsequent controller reads never use
  a detached mutation context.
- Critical branch create/update/manager-update/delete, currency create, and
  role-permission assignment were covered, including their lookup/user checks;
  the remaining SQL CRUD functions were migrated in the same mechanical change.
- HTTP user verification uses request context + 5-second timeout. Generic future
  POST/PUT/DELETE API-client calls use a detached 10-second timeout. Response-body
  close cancels the timeout, which remains active while reading the body.
- No new transaction boundary or retry is introduced. `httplib` remains in use
  to preserve parameter encoding, redirects, User-Agent and zero retries. Its
  existing 60-second dial/read-write limits remain; the shorter context is the
  overall bound. Outbound code creates no IDs.

Model/API Go function signatures have changed to require context; there are no
context-free compatibility wrappers that could accidentally lose request IDs.
No external Go callers of this local service module were found. In-memory sample
object/user functions are unchanged: they perform no I/O. No queue/cache/job or
consumer integration was found. There are no remaining nonmigrated SQL/HTTP paths
in the checked-in service; a live MySQL cancellation/locking check is still needed.

## Outbound destination inventory and forwarding allowlist

| Destination in checked-in runtime code/config | Classification | Behavior |
| --- | --- | --- |
| `localhost:8083`, `customerBaseUrl`, `/v1/users/verify-user/:id` | Internal customer service | Same IDs forwarded only while its exact authority is allowlisted |
| `localhost:3306`, configured MySQL DSNs | Internal database | IDs remain in context/logs, not sent as HTTP headers or injected into SQL |
| Any HTTP destination not explicitly allowlisted, including redirect targets | External/untrusted for tracing | Call proceeds with all three trace headers removed |

`TRACE_INTERNAL_HOSTS` overrides comma-separated `trace_internal_hosts`.
Checked-in development allowlist: `localhost:8083`. An explicitly empty env
value denies all forwarding. Configure production authorities before deployment;
do not infer trust from DNS suffixes or private-address ranges. Matching is
case-insensitive exact URL authority **including port**, no wildcards. URLs with
userinfo are never eligible. All three trace headers (even noncanonical header
map keys) are removed on **every** RoundTrip, then sanitized context values are
reapplied only to allowed destinations. This includes same-host and cross-host
redirects; empty sessions do not inherit a caller-supplied session header. The
allowlist controls trace disclosure, not destination authorization/SSRF defenses.

No external service HTTP calls are present. `localhost:3000`, `localhost:3001`,
and `localhost:8000` are CORS browser origins, **not** backend outbound calls.
The SSH deployment host `185.211.5.90` in `.github/workflows/go.yml` is
external infrastructure (not service request traffic); `github.com` is its
external source-control host. Neither receives trace headers from this implementation. Swagger's
browser assets/docs are not backend integrations.

## What the old source sent to loggers (locations, never values)

This is a **pre-change source call-site inventory**, not an assertion about what
was emitted in a running deployment today. Production logs were not accessed.
Line numbers below refer to base commit `70d0107` before this change.

| Old location | Logged/supplied data and risk |
| --- | --- |
| `main.go:17,20,34` | Raw configuration error; Beego file sink; SQL debugging globally enabled. File sink was `../logs/system_application.log`; some console/direct ORM output bypassed it. |
| `controllers/functions/userFunc.go:17,31,40,46` | User ID, raw outbound error (may contain URL), raw HTTP response object including response headers (potential Set-Cookie/tokens), and user response DTO. Never safe to treat whole response/DTO formatting as redacted. |
| `controllers/branches.go:43,109,228` | Submitted user ID, branch ID, upstream status description. |
| `controllers/branches.go:70,82,112,178,223,233,271,276,282,306` | Raw database/service errors; duplicate-key errors can include business data/PII. Other lines logged fixed messages. |
| `controllers/countries.go:51,56,145`; `controllers/currencies.go:52,139`; `controllers/roles.go:63,67`; `controllers/status.go:126` | Raw errors, plus role path ID at `roles.go:63`. |
| `controllers/role_permissions.go:55,60,65` | Body-supplied action, permission code, role ID. |
| `models/currencies.go:43,55` | Entire currency model objects, including audit fields. |
| `models/{actions,branches,countries,currencies,permissions,role_permissions,roles,status,users}.go`, update/delete `fmt.Println` calls | Affected-row counts directly to stdout, without correlation fields. |
| `tests/default_test.go:28` | Entire HTTP response body in the generated test. Removed; the unregistered `/v1/object` smoke endpoint was replaced with legacy-byte-preservation checks. |
| Beego v2.3.4 `client/orm/orm_log.go:debugLogQueies`, enabled by old `main.go:34` | SQL and bound values, including insert/update fields, potentially full user PII and authentication-related data from `models/users.go`. |
| Beego v2.3.4 `server/web/config.go:defaultRecoverPanic` | Panic value, requested path, multiple stack lines; dev-mode response could expose the panic and stack to clients. |
| Beego v2.3.4 `server/web/router.go` dev request log; `server/web/server.go:LogAccess` | Development path log active by default. Explicit access logging defaults off, but if enabled it uses RequestURI (query values), remote IP and request metadata such as Referer/User-Agent. |

**Credentials/headers/bodies assessment:** No explicit application statement
logging inbound Authorization, request cookies, passwords, or complete request
bodies was found. That is not proof they were absent from existing production
logs: SQL debug values, whole response headers/DTOs, raw errors, panic values,
and the old test's response body are indirect disclosure paths. The legacy
httplib debug-dump option is not enabled here. Existing `conf/app.conf:8–11`
contains active/commented plaintext DB credentials in DSNs; they are **not
reproduced here** and were not deliberately logged as DSN strings by application
code. Configuration/driver diagnostics can disclose connection details; exposure
and rotation should be assessed. Move/rotate those already-committed credentials
in a separate secrets-management change. This PR does not silently change DSNs.

Legacy response bodies still include raw errors and user data in places; that
client-visible behavior is intentionally preserved under the explicit approval.
No new logger copies those bodies.

### Remaining nonmigrated logging calls

- Application controllers/models: **none** of the old Beego/fmt print calls remain.
- `internal/observability/framework.go`: intentional Beego logger adapter setup,
  fixed-message legacy/driver bridges, with empty IDs because no context exists.
- Immutable `third_party/go-common/trace/trace.go`: upstream logger/access APIs and
  unused `Recover` retain upstream behavior by design; do not call unsafe helpers.
- Framework/vendor source is not edited. Its ordinary logger/diagnostic output is
  intercepted as described; direct library `fmt`/stderr startup/runtime output
  outside these interfaces cannot be guaranteed context-aware. No application
  file logging remains.

## Migration proposal, NOT applied

[`docs/proposals/observability_columns.sql`](proposals/observability_columns.sql)
is standalone and outside all startup/auto-run directories. Only `branches` and
`currencies` are proposed: nullable `VARCHAR(64)`
`observability_request_id`, `trace_id`, `session_id`. Lookup tables and `users`
are excluded. DDL is commented out. Read-only preflight queries collect row
counts/size, engine/version, charset and table shape; comments cover growth,
metadata locks, version-specific INSTANT support, backup/replica/disk checks,
smaller-table-first application order, verification, partial failure and rollback.
Actual counts, sizes, engine and version are **unknown** without target DB access.
There are no ORM changes or automatic ID persistence even if an operator later
approves this DDL. Whether the columns describe creation or last mutation needs
a separately approved persistence design.

## Go, dependencies, and imports

`go.mod` was already Go 1.22: **no language/toolchain bump or bump commit** was
needed, and no toolchain directive was added. Existing loop/callback sites were
grepped before edits; no existing asynchronous loop-variable capture was found.
New concurrent tests pass loop values explicitly. CI setup was aligned from
1.20 to 1.22, without enabling CI tests or changing the SSH deployment build.
The remote server Go version is not known; upgrade servers to 1.24+ before deploy
as planned. The tracked prebuilt `system_service` binary is not changed and must
not be mistaken for a rebuilt deliverable.

New dependency: local source-pinned `github.com/msys/go-common v0.0.0` replacement;
its required `github.com/google/uuid v1.6.0` is declared indirect in the root module.
**No `go.sum` was generated or edited.** The immutable nested module's `go.mod`
is also copied verbatim, not tidied locally.

Added production imports (reused Beego/MySQL imports are not new dependencies):

- Shared: `github.com/msys/go-common/trace`; its immutable source imports
  `github.com/google/uuid`.
- Local: `system_service/internal/observability` in main, SQL models, HTTP client,
  user helper and the controllers with migrated logging.
- `api/client.go`: `context`, `io`, `net/url`, `os`, `strings`, `time`, Beego `server/web`
  for the existing config mechanism, and shared/local packages above.
- SQL models: `context` plus the local integration package; no new ORM imports.
- `main.go`: `context`, `os`, local integration; MySQL changes from blank to named
  import to install the safe driver logger.
- New integration implementation: stdlib `bufio`, `context`, `encoding/json`,
  `errors`, `fmt`, `io`, `log`, `log/slog`, `net`, `net/http`, `os`, `runtime`,
  `strconv`, `strings`, `time`; existing Beego `client/orm`, `core/logs`,
  `server/web`, `server/web/context`; shared trace package.
- Tests additionally use only standard library (`bytes`, `crypto/sha256`,
  `database/sql`, `database/sql/driver`, `net/http/httptest`, `path/filepath`,
  `sync`, `testing`, etc.) and existing Beego/CORS/shared imports. No test dependency
  was added. The old generated test's Goconvey import was removed; dependency
  pruning is left to your `go mod tidy`.

## Validation: what actually ran

**No Go unit tests, race tests, build, vet, service process, or live DB checks ran.**
There is no `go` or native `gofmt` executable in the sandbox (`go version` returned
command not found). Installing/generating dependency checksums was deliberately
not attempted.

Checks actually performed:

- GitHub contents API retrieval and independent re-fetch plus `cmp` for all three
  pinned files: byte-identical. SHA-256 matches the integrity test constants.
- Go-source parsing/formatting via `@wasm-fmt/gofmt@0.7.3` from an isolated `/tmp`
  tools directory, excluding immutable source. This is a formatting/syntax check,
  **not a Go type check or test execution**; no npm files were added to this repo.
- `git diff --check`: passed.
- `git diff --exit-code -- go.sum`: unchanged.
- Source comparison against HEAD: model struct declarations and all legacy
  response constructors/assignments/status-setting/encoding statements unchanged.
- Source searches: all SQL terminal operations use context-aware variants; all
  51 SQL model function signatures/call sites migrated; no old application log
  calls remain; no queues/cache/jobs found; ID uses confined to logging/context/
  propagation/response correlation; no ORM field or key changes.

### Tests added (not yet executed)

- Header boundaries/valid/missing/invalid/injection/unicode/duplicates; fallback,
  uniqueness and concurrent isolation.
- Response headers, new error body request ID, panic code/message and no client
  stack; string/Stringer/map/slice/nil panic values, `ErrAbort`, committed/flush
  panic; success/error/early/static/preflight/bad-method paths and access count,
  status, route, bytes, duration, including `LOG_LEVEL=error`.
- Secrets in query/body/Authorization/cookie/User-Agent/invalid method/panic and
  diagnostic messages excluded from structured logs.
- Real routed malformed-query legacy errors, raw object/string/empty fixtures,
  registered Abort and actual framework error bytes/status compared before/after
  integration (no database needed).
- HTTP same-ID forwarding, per-hop internal/external redirects, exact-authority
  allowlist fail-closed behavior, cancellation, detached state-changing calls,
  response-body timeout, and original parameter/JSON encoding.
- Context helper cancellation/bounded deadlines, and stdlib fake SQL driver tests
  proving critical insert contexts reach `database/sql` with IDs and detached
  deadlines, while a canceled read stays canceled. This is not MySQL integration.
- Immutable source hash/addition guard. Preserved nested upstream tests have the
  known contradictory assertion described in their README; root tests do not
  include that nested module.

### Commands for you to run

From the repository root, with Go 1.24+ installed and a C compiler for race tests:

```sh
go version
go mod tidy
git diff -- go.mod go.sum
go build ./...
go vet ./...
go test ./...
go test -race ./...
go test ./internal/observability ./api ./models -count=20
git diff --check
```

Review `tidy` output rather than accepting unrelated dependency upgrades. Do not
run recursive format/tidy commands inside `third_party/go-common`. Root tests
verify the pinned bytes. Before rollout, run a staging MySQL exercise for branch
create/update/delete, currency creation and role-permission assignment: verify
caller-canceled reads stop, writes already initiated remain bounded/detached,
no duplicate mutations/retries occur, IDs match gateway and customer-service
logs, and legacy statuses/bodies match expected clients. The schema proposal is
not part of these tests and must not be applied as a setup step.

## Illustrative output (synthetic, not captured from a running service)

```json
{"time":"2026-11-28T21:00:00Z","level":"INFO","msg":"database row created","service":"system_service","session_id":"session_demo1","trace_id":"trace_demo01","request_id":"request_demo1","entity":"branches","branch_id":42}
{"time":"2026-11-28T21:00:00Z","level":"INFO","msg":"access","service":"system_service","session_id":"session_demo1","trace_id":"trace_demo01","request_id":"request_demo1","method":"GET","path":"/v1/branches/42","matched_route":"/v1/branches/:id","upstream_service":"","upstream_status":0,"upstream_duration_ms":0,"duration_ms":4,"bytes":2,"remote_ip":"","user_agent":"","attempt":0,"status":200,"outcome":"","error_type":"","lb_request_id":"","panic":false}
```

An unexpected panic before response commitment returns:

```json
{"error":{"code":"internal_error","message":"Internal server error","request_id":"request_demo1"}}
```

The response also has `X-Request-Id: request_demo1` and matching `X-Trace-Id` from
its request context, even when the body is an untouched legacy error.

## Open questions / rollout prerequisites

1. Confirm the exact production customer-service authority/port for
   `TRACE_INTERNAL_HOSTS`. No production host was guessed or auto-trusted.
2. Is an upstream pin with the requested `Resolve`/`Detached`/`Forwarder`/queue API
   intended? This approved pin lacks them; a future upstream update requires new
   approval rather than editing the copy. Resolve the contradictory upstream test
   upstream before adopting a new pin.
3. Confirm 5-second read and 10-second mutation budgets suit production latency.
   DB existence reads intentionally remain caller-cancellable.
4. Review target DB preflight results and confirm whether only branches/currencies
   should receive observability columns. Approve persistence semantics separately.
5. Assess/rotate already-committed DSN credentials and evaluate old log retention
   for SQL-debug/response data exposure. Legacy client error disclosure is unchanged.
6. Complete Go build/tests and live staging verification before deployment. The
   earlier reply to another system_service plan was not available in this
   conversation; any additional rules not restated here still need confirmation.
