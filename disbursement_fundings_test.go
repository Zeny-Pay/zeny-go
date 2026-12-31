package zeny

import (
	"context"
	"strings"
	"testing"
)

const quoteJSON = `{"object":"disbursement_funding_quote","amount":{"value":"500000.00","currency":"IDR"},"fee":{"value":"2500.00","currency":"IDR"},"total":{"value":"502500.00","currency":"IDR"},"available":{"value":"900000.00","currency":"IDR"},"covered":true}`

const fundingJSON = `{"object":"disbursement_funding","id":"bmv_1","amount":{"value":"500000.00","currency":"IDR"},"fee":{"value":"2500.00","currency":"IDR"},"total":{"value":"502500.00","currency":"IDR"},"createdAt":"2026-12-31T03:00:00Z"}`

// TestDisbursementFundings prices a move, books it at the total quoted under
// the caller's key, and lists what it did to the disbursement balance.
func TestDisbursementFundings(t *testing.T) {
	c, f := newTest(t, reply{200, quoteJSON, nil}, reply{201, fundingJSON, nil}, reply{200, txnPage("txn_1", false, ""), nil})
	ctx := context.Background()
	q, err := c.DisbursementFundings.Quote(ctx, "500000")
	if err != nil {
		t.Fatal(err)
	}
	if !q.Covered || q.Fee.Value != "2500.00" || q.Total.Value != "502500.00" || q.LastResponse == nil {
		t.Fatalf("decoded %+v", q)
	}
	m, err := c.DisbursementFundings.Create(ctx, &CreateDisbursementFundingParams{
		Amount: &MoneyInput{Value: "500000", Currency: "IDR"}, ExpectedTotal: &MoneyInput{Value: q.Total.Value, Currency: "IDR"},
	}, &RequestOptions{IdempotencyKey: "move-1"})
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != "bmv_1" || m.Total.Value != "502500.00" || m.LastResponse == nil {
		t.Fatalf("decoded %+v", m)
	}
	if _, err := c.Balance.ListTransactions(ctx, &ListBalanceTransactionsParams{Balance: BalanceDisbursement}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /api/merchant/v1/disbursement-fundings/quote?amount=500000",
		"POST /api/merchant/v1/disbursement-fundings?",
		"GET /api/merchant/v1/balance-transactions?balance=disbursement",
	}
	for i, r := range f.requests {
		if got := r.method + " " + r.path + "?" + r.query; got != want[i] {
			t.Errorf("request %d\n got: %s\nwant: %s", i, got, want[i])
		}
	}
	if sent := f.requests[1]; sent.header.Get("Idempotency-Key") != "move-1" || !strings.Contains(string(sent.body), `"expectedTotal":{"value":"502500.00","currency":"IDR"}`) {
		t.Errorf("sent key %q, body %s", sent.header.Get("Idempotency-Key"), sent.body)
	}
}

// TestDisbursementFundingsRefusedBeforeSending: a call with nothing to ask
// makes no request.
func TestDisbursementFundingsRefusedBeforeSending(t *testing.T) {
	c, f := newTest(t)
	if _, err := c.DisbursementFundings.Quote(context.Background(), " "); err == nil {
		t.Error("an empty amount was quoted")
	}
	if _, err := c.DisbursementFundings.Create(context.Background(), nil); err == nil {
		t.Error("a move without params was sent")
	}
	if len(f.requests) != 0 {
		t.Errorf("%d requests were sent", len(f.requests))
	}
}
