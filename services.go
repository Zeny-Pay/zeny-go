package zeny

import (
	"context"
	"errors"
	"iter"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// path checks an id and escapes it into a route. An id with the wrong prefix
// fails before any request, so a mixed-up id never reaches the API.
func path(prefix, template, id string) (string, error) {
	if id == "" || !strings.HasPrefix(id, prefix) || len(id) == len(prefix) {
		if prefix == "" {
			return "", errors.New("zeny: id must not be empty")
		}
		return "", errors.New(`zeny: id must start with "` + prefix + `"`)
	}
	return strings.Replace(template, "{id}", url.PathEscape(id), 1), nil
}

func call[T any](ctx context.Context, t *transport, r request, set func(*T, *Response)) (*T, error) {
	out := new(T)
	meta, err := t.do(ctx, r, out)
	if err != nil {
		return nil, err
	}
	set(out, meta)
	return out, nil
}

// ---- Payment links ----

// PaymentLinksService creates and manages payment links (pl_…).
type PaymentLinksService struct{ t *transport }

func setLink(l *PaymentLink, r *Response)     { l.LastResponse = r }
func setList(l *PaymentLinkList, r *Response) { l.LastResponse = r }
func setPayment(p *Payment, r *Response)      { p.LastResponse = r }
func setPayout(p *Payout, r *Response)        { p.LastResponse = r }
func setTestFunds(f *TestFunds, r *Response)  { f.LastResponse = r }

// Create makes an active payment link; share its URL with payers.
func (s *PaymentLinksService) Create(ctx context.Context, params *CreatePaymentLinkParams, opts ...*RequestOptions) (*PaymentLink, error) {
	if params == nil {
		return nil, errors.New("zeny: params must not be nil")
	}
	return call(ctx, s.t, request{method: http.MethodPost, path: "/payment-links", body: params, opts: first(opts)}, setLink)
}

// Retrieve reads a payment link, a canceled one included.
func (s *PaymentLinksService) Retrieve(ctx context.Context, id string) (*PaymentLink, error) {
	p, err := path("pl_", "/payment-links/{id}", id)
	if err != nil {
		return nil, err
	}
	return call(ctx, s.t, request{method: http.MethodGet, path: p}, setLink)
}

// List reads one page of payment links, newest first. params may be nil.
func (s *PaymentLinksService) List(ctx context.Context, params *ListPaymentLinksParams) (*PaymentLinkList, error) {
	q := url.Values{}
	if params != nil {
		set := func(k, v string) {
			if v != "" {
				q.Set(k, v)
			}
		}
		set("status", string(params.Status))
		set("createdFrom", params.CreatedFrom)
		set("createdTo", params.CreatedTo)
		if params.Limit > 0 {
			q.Set("limit", strconv.Itoa(params.Limit))
		}
		set("cursor", params.Cursor)
		set("source", params.Source)
	}
	return call(ctx, s.t, request{method: http.MethodGet, path: "/payment-links", query: q}, setList)
}

// All walks every page of List, starting from params (which may be nil).
// Stop early by breaking out of the loop; an error ends the walk.
//
//	for link, err := range client.PaymentLinks.All(ctx, nil) {
//		if err != nil { return err }
//		fmt.Println(link.ID)
//	}
func (s *PaymentLinksService) All(ctx context.Context, params *ListPaymentLinksParams) iter.Seq2[*PaymentLink, error] {
	return func(yield func(*PaymentLink, error) bool) {
		p := ListPaymentLinksParams{}
		if params != nil {
			p = *params
		}
		for {
			page, err := s.List(ctx, &p)
			if err != nil {
				yield(nil, err)
				return
			}
			for _, l := range page.Data {
				if !yield(l, nil) {
					return
				}
			}
			if !page.HasMore || page.NextCursor == "" {
				return
			}
			if page.NextCursor == p.Cursor {
				yield(nil, &Error{Type: "api_error", Code: "unexpected_response", Message: "The Zeny API returned the same page cursor twice."})
				return
			}
			p.Cursor = page.NextCursor
		}
	}
}

// Search finds links by part of their name, a whole order number
// (Reference) or a whole pl_ id, newest first. It only reads; it is a POST
// so the term stays out of URLs and logs.
func (s *PaymentLinksService) Search(ctx context.Context, params *SearchPaymentLinksParams) (*PaymentLinkList, error) {
	if params == nil || strings.TrimSpace(params.Query) == "" {
		return nil, errors.New("zeny: search needs a query")
	}
	return call(ctx, s.t, request{method: http.MethodPost, path: "/payment-links/search", body: params}, setList)
}

// Close stops an active link from taking payments.
func (s *PaymentLinksService) Close(ctx context.Context, id string) (*PaymentLink, error) {
	return s.action(ctx, id, "close")
}

// Reopen lets a closed link take payments again.
func (s *PaymentLinksService) Reopen(ctx context.Context, id string) (*PaymentLink, error) {
	return s.action(ctx, id, "reopen")
}

// Cancel ends a link that took no payment; final. A link that took a
// payment answers ErrConflict: close it instead.
func (s *PaymentLinksService) Cancel(ctx context.Context, id string) (*PaymentLink, error) {
	return s.action(ctx, id, "cancel")
}

func (s *PaymentLinksService) action(ctx context.Context, id, action string) (*PaymentLink, error) {
	p, err := path("pl_", "/payment-links/{id}/"+action, id)
	if err != nil {
		return nil, err
	}
	return call(ctx, s.t, request{method: http.MethodPost, path: p}, setLink)
}

// ---- Payments ----

// PaymentsService reads payments.
type PaymentsService struct{ t *transport }

// Retrieve reads a payment, such as the one a payment.paid webhook names.
// Read it before you fulfil an order: it is the source of truth.
func (s *PaymentsService) Retrieve(ctx context.Context, id string) (*Payment, error) {
	p, err := path("", "/payments/{id}", id)
	if err != nil {
		return nil, err
	}
	return call(ctx, s.t, request{method: http.MethodGet, path: p}, setPayment)
}

// ---- Payouts ----

// PayoutsService creates, reads and cancels payouts.
type PayoutsService struct{ t *transport }

// Create requests a payout and reserves its money from the available
// balance. Pass the same IdempotencyKey to retry it safely.
func (s *PayoutsService) Create(ctx context.Context, params *CreatePayoutParams, opts ...*RequestOptions) (*Payout, error) {
	if params == nil {
		return nil, errors.New("zeny: params must not be nil")
	}
	return call(ctx, s.t, request{method: http.MethodPost, path: "/payouts", body: params, opts: first(opts)}, setPayout)
}

// Retrieve reads a payout.
func (s *PayoutsService) Retrieve(ctx context.Context, id string) (*Payout, error) {
	p, err := path("", "/payouts/{id}", id)
	if err != nil {
		return nil, err
	}
	return call(ctx, s.t, request{method: http.MethodGet, path: p}, setPayout)
}

// Cancel cancels a payout that was not sent yet.
func (s *PayoutsService) Cancel(ctx context.Context, id string, opts ...*RequestOptions) (*Payout, error) {
	p, err := path("", "/payouts/{id}/cancel", id)
	if err != nil {
		return nil, err
	}
	return call(ctx, s.t, request{method: http.MethodPost, path: p, opts: first(opts)}, setPayout)
}

// ---- Test funds ----

// TestFundsService credits Sandbox test funds.
type TestFundsService struct{ t *transport }

// Create credits test funds to the balance. Sandbox (sk_test_) keys only.
func (s *TestFundsService) Create(ctx context.Context, params *CreateTestFundsParams, opts ...*RequestOptions) (*TestFunds, error) {
	if params == nil {
		return nil, errors.New("zeny: params must not be nil")
	}
	return call(ctx, s.t, request{method: http.MethodPost, path: "/test-funds", body: params, opts: first(opts)}, setTestFunds)
}

func first(opts []*RequestOptions) *RequestOptions {
	if len(opts) > 0 {
		return opts[0]
	}
	return nil
}

// ---- Own QRIS ----

// OwnQRISService asks for a QRIS registered in the business's own name. Staff
// check every request before it goes on to the QRIS issuer, which decides.
type OwnQRISService struct{ t *transport }

func setOwnQRIS(o *OwnQRIS, r *Response) { o.LastResponse = r }

// Retrieve reads where your business stands and which details to send.
func (s *OwnQRISService) Retrieve(ctx context.Context) (*OwnQRIS, error) {
	return call(ctx, s.t, request{method: http.MethodGet, path: "/own-qris"}, setOwnQRIS)
}

// Request asks for your business's own QRIS. Sending it twice changes
// nothing, so it is safe to retry.
func (s *OwnQRISService) Request(ctx context.Context, params *RequestOwnQRISParams) (*OwnQRIS, error) {
	if params == nil || params.ConsentVersion == "" {
		return nil, errors.New("zeny: request needs the ConsentVersion your business agreed to")
	}
	return call(ctx, s.t, request{method: http.MethodPost, path: "/own-qris/request", body: params}, setOwnQRIS)
}

// RetrieveForSubBusiness reads where your client sub-business (biz_…)
// stands. Platforms only.
func (s *OwnQRISService) RetrieveForSubBusiness(ctx context.Context, id string) (*OwnQRIS, error) {
	p, err := path("biz_", "/sub-businesses/{id}/own-qris", id)
	if err != nil {
		return nil, err
	}
	return call(ctx, s.t, request{method: http.MethodGet, path: p}, setOwnQRIS)
}

// RequestForSubBusiness asks for your sub-business's own QRIS: a managed
// client's with your client's own consent record (Consent), an owned
// account's with the notice version you agreed to (ConsentVersion).
// Platforms only.
func (s *OwnQRISService) RequestForSubBusiness(ctx context.Context, id string, params *RequestSubBusinessOwnQRISParams) (*OwnQRIS, error) {
	if params == nil || (params.Consent == nil && params.ConsentVersion == "") {
		return nil, errors.New("zeny: request needs your client's Consent, or your ConsentVersion for an owned account")
	}
	p, err := path("biz_", "/sub-businesses/{id}/own-qris/request", id)
	if err != nil {
		return nil, err
	}
	return call(ctx, s.t, request{method: http.MethodPost, path: p, body: params}, setOwnQRIS)
}

// ---- Balance ----

// BalanceService reads the balance and the movements of its available money.
type BalanceService struct{ t *transport }

func setBalance(b *Balance, r *Response)                     { b.LastResponse = r }
func setTransactions(l *BalanceTransactionList, r *Response) { l.LastResponse = r }

// Retrieve reads your business's balance.
func (s *BalanceService) Retrieve(ctx context.Context) (*Balance, error) {
	return call(ctx, s.t, request{method: http.MethodGet, path: "/balance"}, setBalance)
}

// ListTransactions reads one page of your balance's movements, newest
// first. params may be nil.
func (s *BalanceService) ListTransactions(ctx context.Context, params *ListBalanceTransactionsParams) (*BalanceTransactionList, error) {
	return s.list(ctx, "/balance-transactions", params)
}

// AllTransactions walks every page of ListTransactions, like PaymentLinks.All.
func (s *BalanceService) AllTransactions(ctx context.Context, params *ListBalanceTransactionsParams) iter.Seq2[*BalanceTransaction, error] {
	return s.all(ctx, "/balance-transactions", params)
}

// RetrieveForSubBusiness reads your sub-business's (biz_…) balance.
// Platforms only.
func (s *BalanceService) RetrieveForSubBusiness(ctx context.Context, id string) (*Balance, error) {
	p, err := path("biz_", "/sub-businesses/{id}/balance", id)
	if err != nil {
		return nil, err
	}
	return call(ctx, s.t, request{method: http.MethodGet, path: p}, setBalance)
}

// ListTransactionsForSubBusiness reads one page of your sub-business's
// (biz_…) balance movements, newest first. params may be nil. Platforms only.
func (s *BalanceService) ListTransactionsForSubBusiness(ctx context.Context, id string, params *ListBalanceTransactionsParams) (*BalanceTransactionList, error) {
	p, err := path("biz_", "/sub-businesses/{id}/balance-transactions", id)
	if err != nil {
		return nil, err
	}
	return s.list(ctx, p, params)
}

// AllTransactionsForSubBusiness walks every page of
// ListTransactionsForSubBusiness. Platforms only.
func (s *BalanceService) AllTransactionsForSubBusiness(ctx context.Context, id string, params *ListBalanceTransactionsParams) iter.Seq2[*BalanceTransaction, error] {
	p, err := path("biz_", "/sub-businesses/{id}/balance-transactions", id)
	if err != nil {
		return func(yield func(*BalanceTransaction, error) bool) { yield(nil, err) }
	}
	return s.all(ctx, p, params)
}

func (s *BalanceService) list(ctx context.Context, p string, params *ListBalanceTransactionsParams) (*BalanceTransactionList, error) {
	q := url.Values{}
	if params != nil {
		set := func(k, v string) {
			if v != "" {
				q.Set(k, v)
			}
		}
		set("type", string(params.Type))
		set("createdFrom", params.CreatedFrom)
		set("createdTo", params.CreatedTo)
		if params.Limit > 0 {
			q.Set("limit", strconv.Itoa(params.Limit))
		}
		set("cursor", params.Cursor)
	}
	return call(ctx, s.t, request{method: http.MethodGet, path: p, query: q}, setTransactions)
}

func (s *BalanceService) all(ctx context.Context, p string, params *ListBalanceTransactionsParams) iter.Seq2[*BalanceTransaction, error] {
	return func(yield func(*BalanceTransaction, error) bool) {
		lp := ListBalanceTransactionsParams{}
		if params != nil {
			lp = *params
		}
		for {
			page, err := s.list(ctx, p, &lp)
			if err != nil {
				yield(nil, err)
				return
			}
			for _, tx := range page.Data {
				if !yield(tx, nil) {
					return
				}
			}
			if !page.HasMore || page.NextCursor == "" {
				return
			}
			if page.NextCursor == lp.Cursor {
				yield(nil, &Error{Type: "api_error", Code: "unexpected_response", Message: "The Zeny API returned the same page cursor twice."})
				return
			}
			lp.Cursor = page.NextCursor
		}
	}
}
