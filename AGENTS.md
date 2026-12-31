# AGENTS.md

`github.com/Zeny-Pay/zeny-go` is the Go SDK for the Zeny Merchant API v1. It
mirrors `@usezeny/node`: payment links, `payments.retrieve`, payouts, moves to the disbursement balance, Sandbox
test funds and webhook verification. Keep the two SDKs at the same routes.

## Rules

- **Standard library only.** No runtime dependency.
- **The contract is `openapi/merchant.v1.json`**, copied from the monorepo by
  `scripts/sync-openapi.sh`. Never invent a field; `contract_test.go` fails
  when a type, route, list filter or event type drifts from it.
- **No money moves twice.** Every POST sends an `Idempotency-Key` (the
  caller's, or a generated UUID) and every retry reuses it. Retry only network
  errors, timeouts, 5xx, 429 and `idempotency_key_in_progress`; every other
  4xx is final. A connection error is `OutcomeUnknown()` and carries the key.
- **Secrets never leak.** The key is never in an error, `String()` or
  `GoString()`; transport errors never quote their cause (it can hold the URL).
- Redirects are never followed (the bearer key would go with them).
- Ids are checked (prefix, non-empty) before any request.
- Webhooks: HMAC-SHA256 over `<ts>.<raw body>` keyed with the whole `whsec_`
  secret, `sha256=<hex>`, constant-time compare, 300 s tolerance, fail closed.
  The golden vector in `webhook_test.go` is shared with the other Zeny SDKs.
- Unknown status strings and event types pass through; never fail on them.

## Commands

`gofmt -l .`, `go vet ./...`, `go test -race ./...`, `go build ./examples/...`.

## Commits and releases

Conventional Commits, no trailers, no AI attribution. A release is a tag
`vX.Y.Z` on `main`; bump `Version` in `client.go` first.
