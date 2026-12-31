// Package zeny is the Go SDK for the Zeny Merchant API: create payment links
// and payouts, read payments, credit Sandbox test funds and verify webhooks.
//
// The payer chooses how to pay (QRIS, virtual account, e-wallet) on Zeny's
// pay page, so the SDK never creates a payment attempt itself.
//
//	client, err := zeny.New(os.Getenv("ZENY_SECRET_KEY"))
//	link, err := client.PaymentLinks.Create(ctx, &zeny.CreatePaymentLinkParams{
//		Name:   "Kopi Susu 1L",
//		Amount: &zeny.MoneyInput{Value: "85000", Currency: "IDR"},
//	})
//	fmt.Println(link.URL) // share it; the payer chooses how to pay
package zeny

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Version is the SDK version, sent in the User-Agent.
const Version = "0.5.0"

// Mode is the environment a secret key belongs to.
type Mode string

const (
	ModeLive Mode = "live" // Production, sk_live_ keys
	ModeTest Mode = "test" // Sandbox, sk_test_ keys
)

// Base URLs per environment; the key prefix picks one.
const (
	LiveBaseURL = "https://api.usezeny.com"
	TestBaseURL = "https://snorlax.usezeny.com"
)

// Printable ASCII only: anything else could break the Authorization header.
var keyPattern = regexp.MustCompile(`^sk_(live|test)_[\x21-\x7E]+$`)

// Client talks to the Zeny Merchant API. One client is safe to share across
// goroutines; make one per secret key.
type Client struct {
	// PaymentLinks creates, lists, searches, closes, reopens and cancels payment links.
	PaymentLinks *PaymentLinksService
	// Payments reads payments, such as the one a payment.paid webhook reports.
	Payments *PaymentsService
	// Payouts creates, reads and cancels payouts.
	Payouts *PayoutsService
	// DisbursementFundings moves money from the available balance to the
	// disbursement balance, which payouts are paid from.
	DisbursementFundings *DisbursementFundingsService
	// TestFunds credits test funds to the balance. Sandbox only.
	TestFunds *TestFundsService
	// Balance reads the balance and its movements, yours or a sub-business's.
	Balance *BalanceService

	mode Mode
	t    *transport
}

// Option changes a Client's defaults.
type Option func(*config) error

type config struct {
	baseURL    string
	maxRetries int
	timeout    time.Duration
	httpClient *http.Client
}

// WithBaseURL overrides the environment's host, for example a white-label
// host. It must be https, or http on localhost.
func WithBaseURL(raw string) Option {
	return func(c *config) error {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("zeny: base URL must be an absolute URL without credentials, query or fragment")
		}
		local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
		if u.Scheme != "https" && !(u.Scheme == "http" && local) {
			return errors.New("zeny: base URL must use https (http only on localhost)")
		}
		c.baseURL = strings.TrimRight(raw, "/")
		return nil
	}
}

// WithMaxRetries sets how many times a safe, transient failure is retried
// (network errors, 5xx, 429, an idempotency key still in progress). Default 2.
func WithMaxRetries(n int) Option {
	return func(c *config) error {
		if n < 0 {
			return errors.New("zeny: max retries must be 0 or more")
		}
		c.maxRetries = n
		return nil
	}
}

// WithTimeout sets the timeout of each HTTP attempt. Default 30 s. The
// context passed to each call bounds the whole call, retries included.
func WithTimeout(d time.Duration) Option {
	return func(c *config) error {
		if d <= 0 {
			return errors.New("zeny: timeout must be above 0")
		}
		c.timeout = d
		return nil
	}
}

// WithHTTPClient replaces the HTTP client, for a proxy or tests. The SDK
// uses a copy: its Transport and Timeout are kept, its CheckRedirect is
// replaced because the SDK never follows a redirect.
func WithHTTPClient(h *http.Client) Option {
	return func(c *config) error {
		if h == nil {
			return errors.New("zeny: http client must not be nil")
		}
		c.httpClient = h
		return nil
	}
}

// New makes a client for a secret key starting with sk_live_ (Production)
// or sk_test_ (Sandbox).
func New(apiKey string, opts ...Option) (*Client, error) {
	if !keyPattern.MatchString(apiKey) {
		return nil, errors.New(`zeny: apiKey must be a secret key starting with "sk_live_" or "sk_test_"`)
	}
	mode := ModeTest
	baseURL := TestBaseURL
	if strings.HasPrefix(apiKey, "sk_live_") {
		mode, baseURL = ModeLive, LiveBaseURL
	}
	cfg := config{baseURL: baseURL, maxRetries: 2, timeout: 30 * time.Second, httpClient: &http.Client{}}
	for _, opt := range opts {
		if err := opt(&cfg); err != nil {
			return nil, err
		}
	}
	t := newTransport(apiKey, cfg)
	return &Client{
		PaymentLinks:         &PaymentLinksService{t: t},
		Payments:             &PaymentsService{t: t},
		Payouts:              &PayoutsService{t: t},
		DisbursementFundings: &DisbursementFundingsService{t: t},
		TestFunds:            &TestFundsService{t: t},
		Balance:              &BalanceService{t: t},
		mode:                 mode,
		t:                    t,
	}, nil
}

// Mode is the environment the client's key belongs to, even when WithBaseURL
// points it at another host.
func (c *Client) Mode() Mode { return c.mode }

// String never shows the key.
func (c *Client) String() string { return fmt.Sprintf("zeny.Client(sk_%s_***)", c.mode) }

// GoString keeps the key out of %#v too.
func (c *Client) GoString() string { return c.String() }
