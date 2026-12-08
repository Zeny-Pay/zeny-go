package zeny

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func sign(secret, ts string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "."))
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func headers(ts, sig string) http.Header {
	h := http.Header{}
	if ts != "" {
		h.Set("Webhook-Timestamp", ts)
	}
	if sig != "" {
		h.Set("Webhook-Signature", sig)
	}
	return h
}

// The vector every Zeny SDK checks against (shared with the WooCommerce plugin).
func TestConstructEventGoldenVector(t *testing.T) {
	const want = "sha256=f5dd82795177768db12e8bc75c61f78f34b289461ed7966a038c48b9fa972f4e"
	if got := sign("whsec_test", "1792552500", []byte(`{"a":1}`)); got != want {
		t.Fatalf("signature = %s, want %s", got, want)
	}
	_, err := ConstructEventWithOptions([]byte(`{"a":1}`), headers("1792552500", want), "whsec_test",
		WebhookOptions{Now: func() time.Time { return time.Unix(1792552500, 0) }})
	if err != nil {
		t.Fatal(err)
	}
}

func TestConstructEvent(t *testing.T) {
	const secret = "whsec_abc"
	now := time.Unix(1_800_000_000, 0)
	ts := strconv.FormatInt(now.Unix(), 10)
	body := []byte(`{"id":"evt_1","object":"event","type":"payment.paid","mode":"live","createdAt":"2026-12-09T00:00:00Z","resourceVersion":3,"data":{"object":{"id":"pay_1","status":"paid","paymentLink":"pl_1","amount":{"value":"150000.00","currency":"IDR"}}}}`)
	opts := WebhookOptions{Now: func() time.Time { return now }}

	t.Run("valid", func(t *testing.T) {
		ev, err := ConstructEventWithOptions(body, headers(ts, sign(secret, ts, body)), secret, opts)
		if err != nil {
			t.Fatal(err)
		}
		if ev.ID != "evt_1" || ev.Type != EventPaymentPaid || ev.Mode != ModeLive || ev.ResourceVersion != 3 {
			t.Fatalf("event = %+v", ev)
		}
		p, err := ev.Payment()
		if err != nil || p.ID != "pay_1" || p.Amount.Value != "150000.00" || p.PaymentLink != "pl_1" {
			t.Fatalf("payment = %+v, %v", p, err)
		}
	})

	t.Run("uppercase hex is accepted", func(t *testing.T) {
		up := "sha256=" + toUpper(sign(secret, ts, body)[len("sha256="):])
		if _, err := ConstructEventWithOptions(body, headers(ts, up), secret, opts); err != nil {
			t.Fatal(err)
		}
	})

	cases := []struct {
		name   string
		h      http.Header
		body   []byte
		secret string
		code   string
	}{
		{"no headers", headers("", ""), body, secret, "signature_missing"},
		{"no signature", headers(ts, ""), body, secret, "signature_missing"},
		{"bad prefix", headers(ts, "sha1="+sign(secret, ts, body)[7:]), body, secret, "signature_malformed"},
		{"short hex", headers(ts, "sha256=abcd"), body, secret, "signature_malformed"},
		{"wrong secret", headers(ts, sign("whsec_other", ts, body)), body, secret, "signature_mismatch"},
		{"body changed", headers(ts, sign(secret, ts, body)), append([]byte(" "), body...), secret, "signature_mismatch"},
		{"timestamp not digits", headers("+1800000000", sign(secret, "+1800000000", body)), body, secret, "timestamp_out_of_tolerance"},
		{"too old", headers("1799999699", sign(secret, "1799999699", body)), body, secret, "timestamp_out_of_tolerance"},
		{"too new", headers("1800000301", sign(secret, "1800000301", body)), body, secret, "timestamp_out_of_tolerance"},
		{"not an object", headers(ts, sign(secret, ts, []byte(`[1]`))), []byte(`[1]`), secret, "invalid_payload"},
		{"not json", headers(ts, sign(secret, ts, []byte(`{x`))), []byte(`{x`), secret, "invalid_payload"},
		{"empty secret", headers(ts, sign("", ts, body)), body, "", "secret_missing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ConstructEventWithOptions(c.body, c.h, c.secret, opts)
			if !errors.Is(err, ErrSignatureVerification) {
				t.Fatalf("err = %v, want a signature error", err)
			}
			if e, _ := AsError(err); e.Code != c.code {
				t.Fatalf("code = %s, want %s", e.Code, c.code)
			}
		})
	}

	t.Run("edges of the window pass", func(t *testing.T) {
		for _, edge := range []string{"1799999700", "1800000300"} {
			if _, err := ConstructEventWithOptions(body, headers(edge, sign(secret, edge, body)), secret, opts); err != nil {
				t.Fatalf("%s: %v", edge, err)
			}
		}
	})
}

func toUpper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - 32
		}
	}
	return string(b)
}
