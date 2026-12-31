# zeny-go

The Go SDK for the [Zeny](https://usezeny.com) Merchant API: create payment links and payouts, read payments, credit Sandbox test funds and verify webhooks. Zero dependencies outside the standard library; Go 1.23 or newer.

The payer chooses how to pay (QRIS, virtual account, e-wallet) on Zeny's pay page, so you never handle a payment method yourself.

```sh
go get github.com/Zeny-Pay/zeny-go
```

[![Go Reference](https://pkg.go.dev/badge/github.com/Zeny-Pay/zeny-go.svg)](https://pkg.go.dev/github.com/Zeny-Pay/zeny-go)

## Quick start

```go
client, err := zeny.New(os.Getenv("ZENY_SECRET_KEY")) // sk_test_… for Sandbox, sk_live_… for Production
if err != nil {
	log.Fatal(err)
}

link, err := client.PaymentLinks.Create(ctx, &zeny.CreatePaymentLinkParams{
	Name:        "Order #1007",
	Amount:      zeny.IDR("150000"),
	MaxPayments: 1,
	Reference:   "ORDER-1007", // your order number; every payment through the link carries it
}, &zeny.RequestOptions{IdempotencyKey: "order-1007-link-1"})
if err != nil {
	log.Fatal(err)
}
fmt.Println(link.URL) // send the payer here
```

The key prefix picks the environment: `sk_test_` talks to the Sandbox (`https://snorlax.usezeny.com`), `sk_live_` to Production (`https://api.usezeny.com`). `client.Mode()` tells you which.

## Webhooks

Verify every webhook with the raw body, byte for byte, then re-read the payment before you fulfil the order:

```go
http.HandleFunc("/webhooks/zeny", func(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	event, err := zeny.ConstructEvent(body, r.Header, os.Getenv("ZENY_WEBHOOK_SECRET"))
	if err != nil {
		http.Error(w, "bad signature", http.StatusBadRequest)
		return
	}
	if event.Type == zeny.EventPaymentPaid {
		sent, err := event.Payment()
		if err != nil {
			http.Error(w, "bad event", http.StatusBadRequest)
			return
		}
		payment, err := client.Payments.Retrieve(r.Context(), sent.ID)
		if err != nil {
			http.Error(w, "retry later", http.StatusInternalServerError) // Zeny retries
			return
		}
		// payment.Status, payment.AmountReceived, payment.PaymentLinkReference…
	}
	w.WriteHeader(http.StatusOK)
})
```

`ConstructEvent` checks the `Webhook-Signature` (HMAC-SHA256 over `<timestamp>.<body>` with your `whsec_…` secret) and that `Webhook-Timestamp` is within 5 minutes. It does not stop a replay inside that window: store each `event.ID` under a unique constraint and skip one you have seen. Skip event types you do not handle; the API may add more.

A full program is in [`examples/webhook`](examples/webhook/main.go).

## What it covers

- `PaymentLinks`: `Create`, `Retrieve`, `List`, `All` (an iterator over every page), `Search` (by part of the name, a whole `Reference` or a whole `pl_` id), `Close`, `Reopen`, `Cancel`
- `Payments`: `Retrieve`
- `Payouts`: `Create`, `Retrieve`, `Cancel` (every payout is approved by a second person at Zeny before it is sent). A payout is paid from your disbursement balance, not from the available balance your payments settle into.
- `DisbursementFundings`: `Quote` and `Create` move money from the available balance to the disbursement balance. A move costs the same as a withdrawal, on top of the amount, and cannot be moved back: show the quote's `Fee` and `Total` first, and send `Total` back as `ExpectedTotal`. A fee that changed since answers `disbursement_funding_fee_changed` and nothing is moved. A top-up by bank transfer, in the dashboard, has no fee from us.
- `TestFunds`: `Create` (Sandbox only)
- `Balance`: `Retrieve`, `ListTransactions` and `AllTransactions` (an iterator over every page) for your own business; `RetrieveForSubBusiness`, `ListTransactionsForSubBusiness` and `AllTransactionsForSubBusiness` for a platform's sub-business (`biz_…`). List the disbursement balance's movements with `Balance: zeny.BalanceDisbursement`. `Pending` is paid money not available yet: `Processing` (the channel's settlement still running), `AwaitingFunds` (settled, money still on its way to the bank) and settled money waiting for `NextSettlementAt`.
- `ConstructEvent`, with `Event.Payment()`, `Event.Payout()`, `Event.PaymentAttempt()` and `Event.Dispute()` to decode the object

`CreatePaymentLinkParams.CustomFields` asks every payer up to 3 questions of your own (`CustomFieldText`, `CustomFieldNumeric` or `CustomFieldDropdown`), such as a job or a field of study; the answers come back as `Payer.CustomFields`. Never ask for an ID number, card or bank details, a password, health or religion: such a label is refused.

The same routes as the [Node SDK](https://www.npmjs.com/package/@usezeny/node). Every other Merchant API route works with plain HTTP: see the API reference in your dashboard.

## Errors and retries

Every API error is a `*zeny.Error`. Match its kind with `errors.Is`:

```go
_, err := client.PaymentLinks.Cancel(ctx, "pl_…")
switch {
case errors.Is(err, zeny.ErrConflict): // the link took a payment: close it instead
case errors.Is(err, zeny.ErrNotFound):
case err != nil:
	if e, ok := zeny.AsError(err); ok {
		log.Printf("%s %s request=%s", e.Type, e.Code, e.RequestID)
	}
}
```

The SDK retries network errors, timeouts, 5xx, 429 and an idempotency key still in progress, twice by default, with jittered backoff and the server's `Retry-After` (capped at 60 s). Every POST carries an `Idempotency-Key`, generated when you pass none, and every retry reuses it, so a retry never moves money twice.

When an error says `OutcomeUnknown()` (no answer arrived, or a POST was accepted but its answer did not decode), the request may have gone through. Retry it with the same key, `e.IdempotencyKey`, or read the object. A fresh key could create a second payout.

Options: `zeny.WithMaxRetries(n)`, `zeny.WithTimeout(d)` (per attempt; the context bounds the whole call), `zeny.WithHTTPClient(h)`, `zeny.WithBaseURL(url)`.

## Money

Amounts are decimal strings with their currency (`zeny.Money{Value: "150000.00", Currency: "IDR"}`), never floats. Compare them as decimals, not as strings: `"150000"` and `"150000.00"` are the same amount.

Price a link in `USD`, `MYR` or `SGD` with `&zeny.MoneyInput{Value: "42.99", Currency: "USD"}`: the payer's card is charged exactly that price, only the card is offered, and you receive rupiah, which follows the exchange rate, less the cost of converting it. The link reads back in its own currency; its payments' `Amount`, `Fees` and `Net` stay in IDR. A currency none of your payment methods can charge is refused with `currency_not_supported`.

## Development

```sh
go test -race ./...
scripts/sync-openapi.sh ../zeny-monorepo   # refresh openapi/ from the monorepo, then go test
```

`contract_test.go` fails when a type, route, list filter or event type no longer matches `openapi/merchant.v1.json`.
