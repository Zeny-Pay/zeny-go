package zeny

import (
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// These tests hold the SDK to the Merchant API contract in openapi/: after
// scripts/sync-openapi.sh, a renamed, added or removed field, route or event
// fails here instead of in a merchant's integration.

type schema struct {
	Properties map[string]json.RawMessage `json:"properties"`
	Required   []string                   `json:"required"`
}

type contract struct {
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Webhooks   map[string]json.RawMessage            `json:"webhooks"`
	Components struct {
		Schemas map[string]schema `json:"schemas"`
	} `json:"components"`
}

func loadContract(t *testing.T) *contract {
	t.Helper()
	raw, err := os.ReadFile("openapi/merchant.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var c contract
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return &c
}

// jsonFields lists a struct's JSON names, skipping "-".
func jsonFields(v any) []string {
	typ := reflect.TypeOf(v)
	var out []string
	for i := range typ.NumField() {
		name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func keys[M ~map[string]V, V any](m M) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestTypesMatchTheContract(t *testing.T) {
	c := loadContract(t)
	cases := []struct {
		schema string
		value  any
	}{
		// Requests: every field the API takes, so none is out of reach.
		{"merchant.payment.v1.CreatePaymentLinkRequest", CreatePaymentLinkParams{}},
		{"merchant.payment.v1.CreatePaymentLinkSupport", CreatePaymentLinkSupport{}},
		{"merchant.payment.v1.PaymentLinkSupportPresetInput", SupportPresetInput{}},
		{"merchant.payment.v1.PaymentLinkCustomFieldInput", CustomFieldInput{}},
		{"merchant.payment.v1.SearchPaymentLinksRequest", SearchPaymentLinksParams{}},
		{"merchant.payout.v1.CreatePayoutRequest", CreatePayoutParams{}},
		{"merchant.balance.v1.CreateTestFundsRequest", CreateTestFundsParams{}},
		{"type.v1.MoneyInput", MoneyInput{}},
		{"merchant.business.v1.RequestOwnQrisRequest", RequestOwnQRISParams{}},
		{"merchant.business.v1.OwnQrisDetails", OwnQRISDetails{}},
		{"merchant.business.v1.SubBusinessClientConsent", ClientConsent{}},
		// Responses: every field the API returns.
		{"type.v1.Money", Money{}},
		{"merchant.payment.v1.PaymentLink", PaymentLink{}},
		{"merchant.payment.v1.PaymentLinkPlatformFee", PaymentLinkPlatformFee{}},
		{"merchant.payment.v1.PaymentLinkSupport", PaymentLinkSupport{}},
		{"merchant.payment.v1.PaymentLinkSupportPreset", SupportPreset{}},
		{"merchant.payment.v1.PaymentLinkInvoice", PaymentLinkInvoice{}},
		{"merchant.payment.v1.PaymentLinkCustomField", CustomField{}},
		{"merchant.payment.v1.PayerCustomField", PayerCustomField{}},
		{"merchant.payment.v1.ListPaymentLinksResponse", PaymentLinkList{}},
		{"merchant.payment.v1.Payment", Payment{}},
		{"merchant.payment.v1.Payer", Payer{}},
		{"merchant.payment.v1.PaymentAttempt", PaymentAttempt{}},
		{"merchant.payment.v1.PaymentMethod", PaymentMethod{}},
		{"type.v1.NextAction", NextAction{}},
		{"type.v1.Failure", Failure{}},
		{"merchant.payment.v1.Fee", Fee{}},
		{"merchant.payment.v1.Settlement", Settlement{}},
		{"merchant.payment.v1.DisputeSummary", DisputeSummary{}},
		{"merchant.payment.v1.Dispute", Dispute{}},
		{"merchant.payout.v1.Payout", Payout{}},
		{"merchant.payout.v1.Fee", Fee{}},
		{"merchant.payout.v1.Destination", Destination{}},
		{"merchant.balance.v1.TestFunds", TestFunds{}},
		{"merchant.business.v1.OwnQris", OwnQRIS{}},
		{"merchant.business.v1.OwnQrisAsk", OwnQRISAsk{}},
		{"merchant.balance.v1.Balance", Balance{}},
		{"merchant.balance.v1.CryptoBalance", CryptoBalance{}},
		{"merchant.balance.v1.BalanceTransaction", BalanceTransaction{}},
		{"merchant.balance.v1.ListBalanceTransactionsResponse", BalanceTransactionList{}},
		{"merchant.payment.v1.PaymentEvent", Event{}},
		{"Error", struct {
			Type      string        `json:"type"`
			Code      string        `json:"code"`
			Message   string        `json:"message"`
			Param     string        `json:"param"`
			Details   []ErrorDetail `json:"details"`
			RequestID string        `json:"requestId"`
		}{}},
	}
	for _, tc := range cases {
		t.Run(tc.schema, func(t *testing.T) {
			s, ok := c.Components.Schemas[tc.schema]
			if !ok {
				t.Fatalf("schema %s is gone from the contract", tc.schema)
			}
			want, got := keys(s.Properties), jsonFields(tc.value)
			if strings.Join(want, ",") != strings.Join(got, ",") {
				t.Fatalf("fields differ\ncontract: %v\nsdk:      %v", want, got)
			}
		})
	}
}

func TestErrorDetailMatchesTheContract(t *testing.T) {
	want := keys(loadContract(t).Components.Schemas["ErrorDetail"].Properties)
	if got := jsonFields(ErrorDetail{}); strings.Join(want, ",") != strings.Join(got, ",") {
		t.Fatalf("fields differ\ncontract: %v\nsdk:      %v", want, got)
	}
}

func TestRoutesExistInTheContract(t *testing.T) {
	paths := loadContract(t).Paths
	routes := map[string]string{
		"/api/merchant/v1/payment-links":                                       "get,post",
		"/api/merchant/v1/payment-links/search":                                "post",
		"/api/merchant/v1/payment-links/{id}":                                  "get",
		"/api/merchant/v1/payment-links/{id}/close":                            "post",
		"/api/merchant/v1/payment-links/{id}/reopen":                           "post",
		"/api/merchant/v1/payment-links/{id}/cancel":                           "post",
		"/api/merchant/v1/payments/{id}":                                       "get",
		"/api/merchant/v1/payouts":                                             "post",
		"/api/merchant/v1/payouts/{id}":                                        "get",
		"/api/merchant/v1/payouts/{id}/cancel":                                 "post",
		"/api/merchant/v1/test-funds":                                          "post",
		"/api/merchant/v1/own-qris":                                            "get",
		"/api/merchant/v1/own-qris/request":                                    "post",
		"/api/merchant/v1/sub-businesses/{subBusinessId}/own-qris":             "get",
		"/api/merchant/v1/sub-businesses/{subBusinessId}/own-qris/request":     "post",
		"/api/merchant/v1/balance":                                             "get",
		"/api/merchant/v1/balance-transactions":                                "get",
		"/api/merchant/v1/sub-businesses/{subBusinessId}/balance":              "get",
		"/api/merchant/v1/sub-businesses/{subBusinessId}/balance-transactions": "get",
	}
	for p, methods := range routes {
		ops, ok := paths[p]
		if !ok {
			t.Errorf("%s is gone from the contract", p)
			continue
		}
		for _, m := range strings.Split(methods, ",") {
			if _, ok := ops[m]; !ok {
				t.Errorf("%s %s is gone from the contract", strings.ToUpper(m), p)
			}
		}
	}
}

func TestListParamsMatchTheContract(t *testing.T) {
	c := loadContract(t)
	txns := "createdFrom,createdTo,cursor,limit,type" // ListBalanceTransactionsParams
	for route, got := range map[string]string{
		"/api/merchant/v1/payment-links":                                       "createdFrom,createdTo,cursor,limit,source,status", // ListPaymentLinksParams
		"/api/merchant/v1/balance-transactions":                                txns,
		"/api/merchant/v1/sub-businesses/{subBusinessId}/balance-transactions": txns,
	} {
		var op struct {
			Parameters []struct {
				Name string `json:"name"`
				In   string `json:"in"`
			} `json:"parameters"`
		}
		if err := json.Unmarshal(c.Paths[route]["get"], &op); err != nil {
			t.Fatal(route, err)
		}
		var want []string
		for _, p := range op.Parameters {
			if p.In == "query" {
				want = append(want, p.Name)
			}
		}
		sort.Strings(want)
		if strings.Join(want, ",") != got {
			t.Errorf("%s query params differ\ncontract: %v\nsdk:      %v", route, want, got)
		}
	}
}

func TestBalanceTransactionTypesMatchTheContract(t *testing.T) {
	var op struct {
		Parameters []struct {
			Name   string `json:"name"`
			Schema struct {
				AnyOf []struct {
					Enum []string `json:"enum"`
				} `json:"anyOf"`
			} `json:"schema"`
		} `json:"parameters"`
	}
	if err := json.Unmarshal(loadContract(t).Paths["/api/merchant/v1/balance-transactions"]["get"], &op); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, p := range op.Parameters {
		if p.Name == "type" {
			for _, a := range p.Schema.AnyOf {
				want = append(want, a.Enum...)
			}
		}
	}
	sort.Strings(want)
	sdk := []string{}
	for _, v := range []BalanceTransactionType{
		BalanceTransactionSettlement, BalanceTransactionPayout, BalanceTransactionReversal,
		BalanceTransactionDisputeHold, BalanceTransactionDisputeRelease, BalanceTransactionDisputeLoss,
		BalanceTransactionTransfer, BalanceTransactionPayment, BalanceTransactionRefund,
		BalanceTransactionConversion, BalanceTransactionTestFunds, BalanceTransactionTopup,
		BalanceTransactionAdjustment,
	} {
		sdk = append(sdk, string(v))
	}
	sort.Strings(sdk)
	if strings.Join(want, ",") != strings.Join(sdk, ",") {
		t.Fatalf("balance transaction types differ\ncontract: %v\nsdk:      %v", want, sdk)
	}
}

func TestEventTypesMatchTheContract(t *testing.T) {
	sdk := []string{
		EventPaymentPaid, EventPaymentExpired, EventPaymentAttemptFailed,
		EventPayoutPaid, EventPayoutFailed, EventPayoutCanceled, EventPayoutRejected,
		EventDisputeOpened, EventDisputeClosed,
		EventRefundSucceeded, EventRefundFailed, EventRefundRejected,
		EventInvoiceCreated, EventInvoicePaid, EventInvoicePaymentFailed, EventInvoiceUncollectible,
		EventSubscriptionActivated, EventSubscriptionCanceled, EventSubscriptionPastDue, EventSubscriptionUnpaid,
		EventSubBusinessVerified, EventSubBusinessRejected, EventSubBusinessActionRequired,
		EventWebhookTest, EventWebhookSignatureCheck,
	}
	sort.Strings(sdk)
	want := keys(loadContract(t).Webhooks)
	if strings.Join(want, ",") != strings.Join(sdk, ",") {
		t.Fatalf("event types differ\ncontract: %v\nsdk:      %v", want, sdk)
	}
}
