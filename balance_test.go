package zeny

import (
	"context"
	"strings"
	"testing"
)

const balanceJSON = `{"object":"balance","available":{"value":"150000.00","currency":"IDR"},"pending":{"value":"50000.00","currency":"IDR"},"processing":{"value":"20000.00","currency":"IDR"},"awaitingFunds":{"value":"0.00","currency":"IDR"},"reserved":{"value":"10000.00","currency":"IDR"},"nextSettlementAt":"2026-12-22T03:00:00Z","pendingIsCeiling":true,"crypto":[{"available":{"value":"1.500000","currency":"USDT"},"reserved":{"value":"0.000000","currency":"USDT"}}]}`

func txnPage(id string, hasMore bool, next string) string {
	return `{"object":"list","data":[{"id":"` + id + `","object":"balance_transaction","type":"payout","amount":{"value":"-10000.00","currency":"IDR"},"balanceAfter":{"value":"140000.00","currency":"IDR"},"sourceId":"po_1","description":"Payout","createdAt":"2026-12-21T03:00:00Z"}],"hasMore":` +
		map[bool]string{true: "true", false: "false"}[hasMore] + `,"nextCursor":"` + next + `"}`
}

func TestBalanceRoutes(t *testing.T) {
	c, f := newTest(t,
		reply{200, balanceJSON, nil},
		reply{200, txnPage("txn_1", false, ""), nil},
		reply{200, balanceJSON, nil},
		reply{200, txnPage("txn_2", false, ""), nil},
	)
	ctx := context.Background()
	b, err := c.Balance.Retrieve(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if b.Available.Value != "150000.00" || b.Processing.Value != "20000.00" || !b.PendingIsCeiling ||
		b.NextSettlementAt == nil || len(b.Crypto) != 1 || b.Crypto[0].Available.Currency != "USDT" || b.LastResponse == nil {
		t.Fatalf("decoded %+v", b)
	}
	l, err := c.Balance.ListTransactions(ctx, &ListBalanceTransactionsParams{Type: BalanceTransactionPayout, Limit: 5, Cursor: "c 1", CreatedFrom: "2026-12-01T00:00:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Data) != 1 || l.Data[0].Type != BalanceTransactionPayout || l.Data[0].Amount.Value != "-10000.00" || l.Data[0].SourceID != "po_1" || l.LastResponse == nil {
		t.Fatalf("decoded %+v", l)
	}
	if _, err := c.Balance.RetrieveForSubBusiness(ctx, "biz_1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Balance.ListTransactionsForSubBusiness(ctx, "biz_1", nil); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /api/merchant/v1/balance",
		"GET /api/merchant/v1/balance-transactions?createdFrom=2026-12-01T00%3A00%3A00Z&cursor=c+1&limit=5&type=payout",
		"GET /api/merchant/v1/sub-businesses/biz_1/balance",
		"GET /api/merchant/v1/sub-businesses/biz_1/balance-transactions",
	}
	if len(f.requests) != len(want) {
		t.Fatalf("%d requests, want %d", len(f.requests), len(want))
	}
	for i, r := range f.requests {
		got := r.method + " " + r.path
		if r.query != "" {
			got += "?" + r.query
		}
		if got != want[i] {
			t.Errorf("request %d\n got: %s\nwant: %s", i, got, want[i])
		}
	}
}

func TestBalanceAllTransactionsWalksEveryPage(t *testing.T) {
	c, f := newTest(t,
		reply{200, txnPage("txn_1", true, "c2"), nil},
		reply{200, txnPage("txn_2", false, ""), nil},
	)
	var ids []string
	for tx, err := range c.Balance.AllTransactionsForSubBusiness(context.Background(), "biz_1", &ListBalanceTransactionsParams{Limit: 1}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, tx.ID)
	}
	if strings.Join(ids, ",") != "txn_1,txn_2" {
		t.Fatalf("ids = %v", ids)
	}
	if len(f.requests) != 2 || f.requests[1].query != "cursor=c2&limit=1" || f.requests[1].path != "/api/merchant/v1/sub-businesses/biz_1/balance-transactions" {
		t.Fatalf("requests = %+v", f.requests)
	}
}

func TestBalanceAllTransactionsStopsOnARepeatedCursor(t *testing.T) {
	c, _ := newTest(t,
		reply{200, txnPage("txn_1", true, "c2"), nil},
		reply{200, txnPage("txn_2", true, "c2"), nil},
	)
	var err error
	n := 0
	for _, e := range c.Balance.AllTransactions(context.Background(), nil) {
		if e != nil {
			err = e
			break
		}
		n++
	}
	if e, ok := AsError(err); !ok || e.Code != "unexpected_response" || n != 2 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestBalanceRefusesABadSubBusinessIDBeforeAnyRequest(t *testing.T) {
	c, f := newTest(t)
	ctx := context.Background()
	calls := map[string]error{}
	_, calls["empty id"] = c.Balance.RetrieveForSubBusiness(ctx, "")
	_, calls["wrong id kind"] = c.Balance.ListTransactionsForSubBusiness(ctx, "pl_1", nil)
	for _, e := range c.Balance.AllTransactionsForSubBusiness(ctx, "biz_", nil) {
		calls["bare prefix"] = e
	}
	for name, err := range calls {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(f.requests) != 0 {
		t.Fatalf("%d requests were sent", len(f.requests))
	}
}
