# Immutable gateway trace source

Source: `7erminal/msys_mobilization_gateway`, commit
`a79a370ee178066e3f5a163ce69f0813cb6b249c`.

Copied **byte-for-byte** using GitHub's contents API:

| File | SHA-256 |
| --- | --- |
| `go.mod` | `e10300ac64833c11c7ae4a8c82af65d44f3c5dfd2cf36d9e430b4c15de4d5908` |
| `trace/trace.go` | `f0b64d94455e6987b27c5128c297faa3d348881738c156b4d3668e417c19035b` |
| `trace/trace_test.go` | `240d88110b538ee6ab755b580c8dad18a96086bfb6ba4977c21d58a2cfeb2433` |

The nested module is `github.com/msys/go-common`, targets Go 1.22, and requires
`github.com/google/uuid v1.6.0`. The service uses a local `replace` to this
source-pinned copy. Do not format, patch, extend, or tidy this nested module.
The root `TestGatewaySourcePin` fails on edits or additions to its trace package.
Future updates must replace source from a reviewed upstream commit, update the
pin/test together, and review the API/security implications.

## Verified API at this commit

- Validation/generation: `SanitizeHeader(name, raw)`, `IsValidID`, `NewID`.
- Context: `WithIDs`, `FromContext`, `WithState`, `FromState`.
- Logging: `Logger`, `Configure`, `ConfigureCapture`, `AccessLog`.
- Headers: `ApplyToHeader`, `ApplyToRequest`, `StripInternalHeaders`.
- Errors: `StandardError`, `Recover`, `ClassifyError`.

It does **not** export `Sanitize`, `Resolve`, `With`, `From`,
`SetResponseHeaders`, `Detached`, `Forwarder`, or queue helpers. These requested
API names are not available at the approved pin. The service integration uses
the actual primitives and has no local `trace` implementation. No queue
integration exists in this service.

The service does not call `Recover`: that helper logs the raw panic value and
argument-bearing debug stack and uses error code `internal`. The service's
Beego recovery hook omits panic values, logs only function/file/line frames,
and returns `internal_error`. Likewise it does not use `StripInternalHeaders`,
which is gateway-facing and would discard inbound IDs. Level/access policy and
stdout-only logging are service integration concerns.

## Upstream test caveat

Preserved upstream `TestStripInternalHeaders_DirectFacing` contradicts itself:
it first requires `X-Forwarded-Host` to be empty, then requires it to equal the
request host. The source intentionally populates that header. This was found
by inspection, **not by running Go tests**. Do not silently patch the pinned
copy. Root `go test ./...` excludes this nested module and tests the service
integration and pin. Running the nested module tests separately is expected to
expose this upstream defect; fix it upstream and approve a new pin if desired.
