package zeny

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fake is a scripted API: each request gets the next reply and is recorded.
type fake struct {
	mu       sync.Mutex
	replies  []reply
	requests []recorded
}

type reply struct {
	status  int
	body    string
	headers map[string]string
}

type recorded struct {
	method, path, query, body string
	header                    http.Header
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, _ := io.ReadAll(r.Body)
	f.requests = append(f.requests, recorded{r.Method, r.URL.Path, r.URL.RawQuery, string(b), r.Header.Clone()})
	rep := reply{status: 500, body: `{"error":{"type":"api_error","code":"no_reply","message":"test ran out of replies"}}`}
	if len(f.replies) > 0 {
		rep, f.replies = f.replies[0], f.replies[1:]
	}
	for k, v := range rep.headers {
		w.Header().Set(k, v)
	}
	w.WriteHeader(rep.status)
	_, _ = io.WriteString(w, rep.body)
}

func newTest(t *testing.T, replies ...reply) (*Client, *fake) {
	t.Helper()
	f := &fake{replies: replies}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c, err := New("sk_test_abc", WithBaseURL(srv.URL), WithTimeout(2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	c.t.sleep = func(context.Context, time.Duration) error { return nil }
	return c, f
}

const linkJSON = `{"id":"pl_1","object":"payment_link","name":"Kopi","amount":{"value":"85000.00","currency":"IDR"},"status":"active","url":"https://pay.example/pl_1","paidCount":0,"createdAt":"2026-12-09T00:00:00Z","expiresAt":null,"maxPayments":1,"reference":"ORD-1"}`

func errBody(typ, code string) string {
	return fmt.Sprintf(`{"error":{"type":%q,"code":%q,"message":"m","param":"amount","details":[{"param":"amount","code":"c","message":"d"}],"requestId":"req_body"}}`, typ, code)
}

func TestNewValidatesKeyAndOptions(t *testing.T) {
	for _, k := range []string{"", "pk_test_x", "sk_test_", "sk_live_a b", "sk_prod_x"} {
		if _, err := New(k); err == nil {
			t.Errorf("New(%q) accepted", k)
		}
	}
	live, _ := New("sk_live_x")
	if live.Mode() != ModeLive || live.t.baseURL != LiveBaseURL {
		t.Fatalf("live client: %v %s", live.Mode(), live.t.baseURL)
	}
	test, _ := New("sk_test_x")
	if test.Mode() != ModeTest || test.t.baseURL != TestBaseURL {
		t.Fatalf("test client: %v %s", test.Mode(), test.t.baseURL)
	}
	if s := fmt.Sprintf("%v %+v %#v", live, live, live); strings.Contains(s, "sk_live_x") {
		t.Fatalf("key leaked in %s", s)
	}
	bad := []Option{WithBaseURL("http://example.com"), WithBaseURL("https://u:p@example.com"), WithBaseURL("not a url"),
		WithMaxRetries(-1), WithTimeout(0), WithHTTPClient(nil)}
	for i, o := range bad {
		if _, err := New("sk_test_x", o); err == nil {
			t.Errorf("bad option %d accepted", i)
		}
	}
	if _, err := New("sk_test_x", WithBaseURL("http://localhost:8080/")); err != nil {
		t.Fatal(err)
	}
}

func TestCreatePaymentLink(t *testing.T) {
	c, f := newTest(t, reply{201, linkJSON, map[string]string{"X-Request-ID": "req_1", "Idempotent-Replayed": "true"}})
	link, err := c.PaymentLinks.Create(context.Background(), &CreatePaymentLinkParams{
		Name: "Kopi", Amount: IDR("85000"), MaxPayments: 1, Reference: "ORD-1",
	}, &RequestOptions{IdempotencyKey: "order-1"})
	if err != nil {
		t.Fatal(err)
	}
	if link.ID != "pl_1" || link.URL == "" || link.Amount.Value != "85000.00" || link.Status != PaymentLinkActive || link.ExpiresAt != nil {
		t.Fatalf("link = %+v", link)
	}
	if lr := link.LastResponse; lr.RequestID != "req_1" || !lr.IdempotentReplayed || lr.IdempotencyKey != "order-1" || lr.StatusCode != 201 {
		t.Fatalf("meta = %+v", lr)
	}
	r := f.requests[0]
	if r.method != "POST" || r.path != "/api/merchant/v1/payment-links" {
		t.Fatalf("request = %s %s", r.method, r.path)
	}
	if r.header.Get("Authorization") != "Bearer sk_test_abc" || r.header.Get("Idempotency-Key") != "order-1" ||
		r.header.Get("Content-Type") != "application/json" || !strings.HasPrefix(r.header.Get("User-Agent"), "zeny-go/") {
		t.Fatalf("headers = %v", r.header)
	}
	var sent map[string]any
	_ = json.Unmarshal([]byte(r.body), &sent)
	want := map[string]any{"name": "Kopi", "amount": map[string]any{"value": "85000", "currency": "IDR"}, "maxPayments": float64(1), "reference": "ORD-1"}
	if fmt.Sprint(sent) != fmt.Sprint(want) {
		t.Fatalf("body = %v, want only the set fields %v", sent, want)
	}
}

func TestRetriesReuseOneIdempotencyKey(t *testing.T) {
	c, f := newTest(t,
		reply{503, errBody("overloaded", "overloaded"), nil},
		reply{409, errBody("idempotency_error", "idempotency_key_in_progress"), nil},
		reply{201, linkJSON, nil},
	)
	if _, err := c.PaymentLinks.Create(context.Background(), &CreatePaymentLinkParams{Name: "Kopi"}); err != nil {
		t.Fatal(err)
	}
	if len(f.requests) != 3 {
		t.Fatalf("requests = %d, want 3", len(f.requests))
	}
	k := f.requests[0].header.Get("Idempotency-Key")
	if len(k) != 36 {
		t.Fatalf("generated key %q is not a UUID", k)
	}
	for _, r := range f.requests {
		if r.header.Get("Idempotency-Key") != k {
			t.Fatal("a retry sent another idempotency key")
		}
	}
}

func TestRetryPolicy(t *testing.T) {
	cases := []struct {
		name     string
		replies  []reply
		attempts int
		sentinel error
	}{
		{"4xx is final", []reply{{400, errBody("invalid_request", "amount_invalid"), nil}}, 1, ErrInvalidRequest},
		{"409 conflict is final", []reply{{409, errBody("conflict", "payment_link_has_payments"), nil}}, 1, ErrConflict},
		{"429 retried until the budget", []reply{{429, errBody("rate_limit", "rate_limit"), nil}, {429, errBody("rate_limit", "rate_limit"), nil}, {429, errBody("rate_limit", "rate_limit"), nil}}, 3, ErrRateLimit},
		{"5xx without a JSON body", []reply{{502, "<html>", nil}, {502, "<html>", nil}, {502, "<html>", nil}}, 3, ErrAPI},
		{"2xx that is not an object", []reply{{200, `[]`, nil}}, 1, ErrAPI},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, f := newTest(t, tc.replies...)
			_, err := c.PaymentLinks.Retrieve(context.Background(), "pl_1")
			if !errors.Is(err, tc.sentinel) {
				t.Fatalf("err = %v, want %v", err, tc.sentinel)
			}
			if len(f.requests) != tc.attempts {
				t.Fatalf("attempts = %d, want %d", len(f.requests), tc.attempts)
			}
		})
	}
}

func TestErrorMapping(t *testing.T) {
	c, _ := newTest(t, reply{404, errBody("not_found", "payment_link_not_found"), map[string]string{"X-Request-ID": "req_hdr"}})
	_, err := c.PaymentLinks.Retrieve(context.Background(), "pl_x")
	e, ok := AsError(err)
	if !ok || !errors.Is(err, ErrNotFound) || errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v", err)
	}
	if e.Code != "payment_link_not_found" || e.Param != "amount" || e.RequestID != "req_body" || e.StatusCode != 404 ||
		len(e.Details) != 1 || e.IdempotencyKey != "" || e.OutcomeUnknown() {
		t.Fatalf("error = %+v", e)
	}
	if !strings.Contains(e.Error(), "payment_link_not_found") || !strings.Contains(e.Error(), "HTTP 404") {
		t.Fatalf("message = %s", e.Error())
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		h    string
		want time.Duration
		ok   bool
	}{
		{"", 0, false}, {"3", 3 * time.Second, true}, {"0", 0, true}, {"600", time.Minute, true},
		{"1.5", 0, false}, {"-1", 0, false}, {"soon", 0, false},
		{now.Add(10 * time.Second).Format(http.TimeFormat), 10 * time.Second, true},
		{now.Add(-time.Hour).Format(http.TimeFormat), 0, true},
	}
	for _, c := range cases {
		got, ok := parseRetryAfter(c.h, now)
		if got != c.want || ok != c.ok {
			t.Errorf("parseRetryAfter(%q) = %v %v, want %v %v", c.h, got, ok, c.want, c.ok)
		}
	}

	c, _ := newTest(t, reply{429, errBody("rate_limit", "rate_limit"), map[string]string{"Retry-After": "7"}}, reply{200, linkJSON, nil})
	var slept []time.Duration
	c.t.sleep = func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }
	if _, err := c.PaymentLinks.Retrieve(context.Background(), "pl_1"); err != nil {
		t.Fatal(err)
	}
	if len(slept) != 1 || slept[0] != 7*time.Second {
		t.Fatalf("slept %v, want the server's 7s", slept)
	}
}

func TestBackoffIsCappedFullJitter(t *testing.T) {
	tr := &transport{jitter: func() float64 { return 1 }}
	for attempt, want := range []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 8 * time.Second} {
		if got := tr.delay(attempt, nil); got != want {
			t.Errorf("delay(%d) = %v, want %v", attempt, got, want)
		}
	}
}

func TestConnectionErrorKeepsKeyAndNoSecret(t *testing.T) {
	c, err := New("sk_test_secretvalue", WithBaseURL("http://127.0.0.1:1"), WithMaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.PaymentLinks.Create(context.Background(), &CreatePaymentLinkParams{Name: "x"}, &RequestOptions{IdempotencyKey: "k-1"})
	e, ok := AsError(err)
	if !ok || !errors.Is(err, ErrConnection) || !e.OutcomeUnknown() || e.IdempotencyKey != "k-1" || e.Code != "network_error" {
		t.Fatalf("err = %#v", err)
	}
	if strings.Contains(err.Error(), "secretvalue") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("error leaks details: %s", err)
	}
}

func TestTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(300 * time.Millisecond) }))
	t.Cleanup(srv.Close)
	c, _ := New("sk_test_x", WithBaseURL(srv.URL), WithTimeout(50*time.Millisecond), WithMaxRetries(0))
	_, err := c.Payments.Retrieve(context.Background(), "pay_1")
	if e, ok := AsError(err); !ok || e.Code != "timeout" {
		t.Fatalf("err = %v", err)
	}
}

func TestCanceledContextStopsRetries(t *testing.T) {
	c, f := newTest(t, reply{503, "", nil}, reply{503, "", nil}, reply{503, "", nil})
	ctx, cancel := context.WithCancel(context.Background())
	c.t.sleep = func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() }
	if _, err := c.Payments.Retrieve(ctx, "pay_1"); err == nil {
		t.Fatal("no error")
	}
	if len(f.requests) != 1 {
		t.Fatalf("attempts = %d after cancel, want 1", len(f.requests))
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	c, f := newTest(t, reply{302, "", map[string]string{"Location": "https://elsewhere.example/"}})
	_, err := c.Payments.Retrieve(context.Background(), "pay_1")
	if !errors.Is(err, ErrAPI) || len(f.requests) != 1 {
		t.Fatalf("err = %v after %d requests", err, len(f.requests))
	}
}

func TestIDsAreCheckedBeforeAnyRequest(t *testing.T) {
	c, f := newTest(t)
	ctx := context.Background()
	calls := map[string]error{}
	_, calls["retrieve wrong prefix"] = c.PaymentLinks.Retrieve(ctx, "pay_1")
	_, calls["close empty"] = c.PaymentLinks.Close(ctx, "")
	_, calls["cancel bare prefix"] = c.PaymentLinks.Cancel(ctx, "pl_")
	_, calls["payment empty"] = c.Payments.Retrieve(ctx, "")
	_, calls["payout empty"] = c.Payouts.Retrieve(ctx, "")
	_, calls["search empty"] = c.PaymentLinks.Search(ctx, &SearchPaymentLinksParams{Query: "  "})
	_, calls["nil params"] = c.Payouts.Create(ctx, nil)
	_, calls["bad key"] = c.TestFunds.Create(ctx, &CreateTestFundsParams{Amount: IDR("1")}, &RequestOptions{IdempotencyKey: "é"})
	for name, err := range calls {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(f.requests) != 0 {
		t.Fatalf("%d requests were sent", len(f.requests))
	}
}

func TestRoutes(t *testing.T) {
	payout := `{"id":"po_1","object":"payout","reference":"r1","amount":{"value":"10000.00","currency":"IDR"},"status":"pending","beneficiary":"ben_1"}`
	c, f := newTest(t,
		reply{200, `{"object":"list","data":[` + linkJSON + `],"hasMore":false,"nextCursor":""}`, nil},
		reply{200, `{"object":"list","data":[],"hasMore":false,"nextCursor":""}`, nil},
		reply{200, linkJSON, nil}, reply{200, linkJSON, nil}, reply{200, linkJSON, nil},
		reply{200, `{"id":"pay/1","object":"payment","status":"paid","metadata":{"order":"7"}}`, nil},
		reply{201, payout, nil}, reply{200, payout, nil}, reply{200, payout, nil},
		reply{201, `{"id":"tf_1","object":"test_funds","amount":{"value":"1.00","currency":"IDR"}}`, nil},
	)
	ctx := context.Background()
	must := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(c.PaymentLinks.List(ctx, &ListPaymentLinksParams{Status: PaymentLinkActive, Limit: 5, Cursor: "c 1"}))
	must(c.PaymentLinks.Search(ctx, &SearchPaymentLinksParams{Query: "ORD-1"}))
	must(c.PaymentLinks.Close(ctx, "pl_1"))
	must(c.PaymentLinks.Reopen(ctx, "pl_1"))
	must(c.PaymentLinks.Cancel(ctx, "pl_1"))
	p, err := c.Payments.Retrieve(ctx, "pay/1")
	must(p, err)
	if p.Metadata["order"] != "7" {
		t.Fatalf("metadata = %v", p.Metadata)
	}
	must(c.Payouts.Create(ctx, &CreatePayoutParams{Reference: "r1", Beneficiary: "ben_1", Amount: IDR("10000")}))
	must(c.Payouts.Retrieve(ctx, "po_1"))
	must(c.Payouts.Cancel(ctx, "po_1"))
	must(c.TestFunds.Create(ctx, &CreateTestFundsParams{Amount: IDR("1")}))

	want := []string{
		"GET /api/merchant/v1/payment-links cursor=c+1&limit=5&status=active",
		"POST /api/merchant/v1/payment-links/search ",
		"POST /api/merchant/v1/payment-links/pl_1/close ",
		"POST /api/merchant/v1/payment-links/pl_1/reopen ",
		"POST /api/merchant/v1/payment-links/pl_1/cancel ",
		"GET /api/merchant/v1/payments/pay/1 ", // the escaped slash arrives decoded in r.URL.Path
		"POST /api/merchant/v1/payouts ",
		"GET /api/merchant/v1/payouts/po_1 ",
		"POST /api/merchant/v1/payouts/po_1/cancel ",
		"POST /api/merchant/v1/test-funds ",
	}
	for i, r := range f.requests {
		if got := r.method + " " + r.path + " " + r.query; got != want[i] {
			t.Errorf("request %d = %q, want %q", i, got, want[i])
		}
		if r.method == "GET" && (r.header.Get("Idempotency-Key") != "" || r.body != "") {
			t.Errorf("GET %s carried a key or body", r.path)
		}
		if r.method == "POST" && r.header.Get("Idempotency-Key") == "" {
			t.Errorf("POST %s carried no key", r.path)
		}
	}
	if f.requests[2].body != "{}" {
		t.Errorf("action body = %q, want {}", f.requests[2].body)
	}
}

func TestAllWalksEveryPage(t *testing.T) {
	page := func(ids []string, more bool, next string) reply {
		var items []string
		for _, id := range ids {
			items = append(items, strings.Replace(linkJSON, `"pl_1"`, `"`+id+`"`, 1))
		}
		return reply{200, fmt.Sprintf(`{"object":"list","data":[%s],"hasMore":%t,"nextCursor":%q}`, strings.Join(items, ","), more, next), nil}
	}
	c, f := newTest(t, page([]string{"pl_a", "pl_b"}, true, "cur2"), page([]string{"pl_c"}, false, ""))
	var got []string
	for l, err := range c.PaymentLinks.All(context.Background(), &ListPaymentLinksParams{Limit: 2}) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, l.ID)
	}
	if strings.Join(got, ",") != "pl_a,pl_b,pl_c" || !strings.Contains(f.requests[1].query, "cursor=cur2") {
		t.Fatalf("got %v, second query %q", got, f.requests[1].query)
	}

	c2, f2 := newTest(t, page([]string{"pl_a", "pl_b"}, true, "cur2"))
	for range c2.PaymentLinks.All(context.Background(), nil) {
		break
	}
	if len(f2.requests) != 1 {
		t.Fatal("breaking out still fetched another page")
	}

	c3, _ := newTest(t, reply{401, errBody("authentication", "invalid_api_key"), nil})
	for _, err := range c3.PaymentLinks.All(context.Background(), nil) {
		if !errors.Is(err, ErrAuthentication) {
			t.Fatalf("err = %v", err)
		}
	}
}
