package zeny

import (
	"context"
	"strings"
	"testing"
	"time"
)

const ownQRISJSON = `{"object":"own_qris","status":"available","returnReason":"","ask":{"village":true,"category":false,"taxNumber":false,"taxCardPhoto":false},"consentVersion":"2026-12-11"}`

func TestOwnQRISRoutes(t *testing.T) {
	c, f := newTest(t, reply{200, ownQRISJSON, nil}, reply{200, ownQRISJSON, nil}, reply{200, ownQRISJSON, nil}, reply{200, ownQRISJSON, nil}, reply{200, ownQRISJSON, nil})
	ctx := context.Background()
	o, err := c.OwnQRIS.Retrieve(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if o.Status != OwnQRISAvailable || !o.Ask.Village || o.ConsentVersion != "2026-12-11" || o.LastResponse == nil {
		t.Fatalf("decoded %+v", o)
	}
	if _, err := c.OwnQRIS.Request(ctx, &RequestOwnQRISParams{Details: &OwnQRISDetails{RegionCode: "31.71.01.1001"}, ConsentVersion: o.ConsentVersion}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.OwnQRIS.RetrieveForSubBusiness(ctx, "biz_1"); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)
	if _, err := c.OwnQRIS.RequestForSubBusiness(ctx, "biz_1", &RequestSubBusinessOwnQRISParams{
		Consent: &ClientConsent{AcceptedAt: at, IP: "203.0.113.7", TermsVersion: "2026-12-11"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.OwnQRIS.RequestForSubBusiness(ctx, "biz_2", &RequestSubBusinessOwnQRISParams{ConsentVersion: "2026-12-11"}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /api/merchant/v1/own-qris",
		`POST /api/merchant/v1/own-qris/request {"details":{"regionCode":"31.71.01.1001"},"consentVersion":"2026-12-11"}`,
		"GET /api/merchant/v1/sub-businesses/biz_1/own-qris",
		`POST /api/merchant/v1/sub-businesses/biz_1/own-qris/request {"consent":{"acceptedAt":"2026-12-07T03:00:00Z","ip":"203.0.113.7","termsVersion":"2026-12-11"}}`,
		`POST /api/merchant/v1/sub-businesses/biz_2/own-qris/request {"consentVersion":"2026-12-11"}`,
	}
	if len(f.requests) != len(want) {
		t.Fatalf("%d requests, want %d", len(f.requests), len(want))
	}
	for i, r := range f.requests {
		if got := strings.TrimSpace(r.method + " " + r.path + " " + r.body); got != want[i] {
			t.Errorf("request %d\n got: %s\nwant: %s", i, got, want[i])
		}
	}
}

func TestOwnQRISRefusesBeforeAnyRequest(t *testing.T) {
	c, f := newTest(t)
	ctx := context.Background()
	consent := &RequestSubBusinessOwnQRISParams{Consent: &ClientConsent{AcceptedAt: time.Now(), IP: "203.0.113.7"}}
	calls := map[string]error{}
	_, calls["no consent version"] = c.OwnQRIS.Request(ctx, &RequestOwnQRISParams{})
	_, calls["nil params"] = c.OwnQRIS.Request(ctx, nil)
	_, calls["neither consent"] = c.OwnQRIS.RequestForSubBusiness(ctx, "biz_1", &RequestSubBusinessOwnQRISParams{})
	_, calls["wrong id kind"] = c.OwnQRIS.RequestForSubBusiness(ctx, "pl_1", consent)
	_, calls["empty id"] = c.OwnQRIS.RetrieveForSubBusiness(ctx, "")
	for name, err := range calls {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(f.requests) != 0 {
		t.Fatalf("%d requests were sent", len(f.requests))
	}
}
