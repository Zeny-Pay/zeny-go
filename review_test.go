package zeny

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMessageMaxLengthZeroIsSent(t *testing.T) {
	c, f := newTest(t, reply{201, linkJSON, nil})
	zero := 0
	_, err := c.PaymentLinks.Create(context.Background(), &CreatePaymentLinkParams{
		Name: "Tip", Support: &CreatePaymentLinkSupport{MessageMaxLength: &zero},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.requests[0].body, `"messageMaxLength":0`) {
		t.Fatalf("body = %s, want messageMaxLength 0 sent", f.requests[0].body)
	}
}

func TestErrorDetailCarriesTheExistingID(t *testing.T) {
	c, _ := newTest(t, reply{409, `{"error":{"type":"conflict","code":"duplicate_reference","message":"m","details":[{"param":"reference","code":"duplicate","message":"d","id":"pl_old"}]}}`, nil})
	_, err := c.PaymentLinks.Create(context.Background(), &CreatePaymentLinkParams{Name: "x", Reference: "R1"})
	e, _ := AsError(err)
	if e == nil || len(e.Details) != 1 || e.Details[0].ID != "pl_old" {
		t.Fatalf("err = %#v", err)
	}
}

func TestUndecodableSuccessOnPostIsOutcomeUnknown(t *testing.T) {
	// A 2xx the types cannot hold: the payout exists, so a fresh key must not be used.
	c, f := newTest(t, reply{201, `{"id":"po_1","amount":"not an object"}`, nil})
	_, err := c.Payouts.Create(context.Background(), &CreatePayoutParams{Reference: "r", Beneficiary: "ben_1", Amount: IDR("1")},
		&RequestOptions{IdempotencyKey: "payout-r"})
	e, ok := AsError(err)
	if !ok || !e.OutcomeUnknown() || e.IdempotencyKey != "payout-r" || len(f.requests) != 1 {
		t.Fatalf("err = %#v after %d requests", err, len(f.requests))
	}
	c2, _ := newTest(t, reply{200, `{"id":"pay_1","amount":"not an object"}`, nil})
	_, err = c2.Payments.Retrieve(context.Background(), "pay_1")
	if e, _ := AsError(err); e == nil || e.OutcomeUnknown() {
		t.Fatalf("a GET that did not decode is not an unknown outcome: %#v", err)
	}
}

func TestCallerCancelIsVisible(t *testing.T) {
	c, _ := newTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := c.Payments.Retrieve(ctx, "pay_1")
	if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrConnection) {
		t.Fatalf("err = %v", err)
	}
}

func TestNegativeToleranceIsRefused(t *testing.T) {
	_, err := ConstructEventWithOptions([]byte(`{}`), headers("1", "sha256=00"), "whsec_x", WebhookOptions{Tolerance: -time.Second})
	if e, _ := AsError(err); e == nil || e.Code != "tolerance_invalid" {
		t.Fatalf("err = %v", err)
	}
}

func TestEventObjectDecodeError(t *testing.T) {
	ev := &Event{Type: EventPayoutPaid}
	ev.Data.Object = []byte(`{"amount":"x"}`)
	_, err := ev.Payout()
	if err == nil || errors.Is(err, ErrSignatureVerification) || !errors.Is(err, ErrAPI) {
		t.Fatalf("err = %v", err)
	}
	ev.Data.Object = []byte(`{"id":"att_1"}`)
	if a, err := ev.PaymentAttempt(); err != nil || a.ID != "att_1" {
		t.Fatalf("attempt = %v, %v", a, err)
	}
	ev.Data.Object = []byte(`{"id":"dp_1"}`)
	if d, err := ev.Dispute(); err != nil || d.ID != "dp_1" {
		t.Fatalf("dispute = %v, %v", d, err)
	}
}

func TestAllStopsOnARepeatedCursor(t *testing.T) {
	page := reply{200, `{"object":"list","data":[],"hasMore":true,"nextCursor":"same"}`, nil}
	c, f := newTest(t, page, page, page)
	var last error
	for _, err := range c.PaymentLinks.All(context.Background(), nil) {
		last = err
	}
	if last == nil || len(f.requests) != 2 {
		t.Fatalf("err = %v after %d requests", last, len(f.requests))
	}
}

func TestHugeRetryAfterIsCapped(t *testing.T) {
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	for _, h := range []string{"99999999999", "99999999999999999999999"} {
		if d, ok := parseRetryAfter(h, now); !ok || d != time.Minute {
			t.Errorf("parseRetryAfter(%q) = %v %v", h, d, ok)
		}
	}
	// A date 1.2 s ahead rounds up to 2 s, never down.
	if d, _ := parseRetryAfter(now.Add(1200*time.Millisecond).Format("Mon, 02 Jan 2006 15:04:05 GMT"), now.Add(-800*time.Millisecond)); d != 2*time.Second {
		t.Errorf("rounded to %v", d)
	}
}
