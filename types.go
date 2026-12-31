package zeny

import (
	"encoding/json"
	"time"
)

// Types follow the Merchant API v1 contract (openapi/merchant.v1.json).
// Status-like strings are typed for convenience, but the API may add values:
// treat one you do not know as "not handled yet", never as an error.

// Money is an amount with its currency. Value is a decimal string at the
// currency's fixed scale ("150000.00" for IDR), never a float.
type Money struct {
	Value    string `json:"value"`
	Currency string `json:"currency"`
}

// MoneyInput is an amount you send. Value is a decimal string without
// thousands separators, such as "150000" or "150000.00".
type MoneyInput struct {
	Value    string `json:"value"`
	Currency string `json:"currency"`
}

// IDR is a shorthand for a rupiah MoneyInput.
func IDR(value string) *MoneyInput { return &MoneyInput{Value: value, Currency: "IDR"} }

// ---- Payment links ----

// PaymentLinkStatus is where a payment link is in its life.
type PaymentLinkStatus string

const (
	PaymentLinkActive   PaymentLinkStatus = "active"   // takes payments
	PaymentLinkClosed   PaymentLinkStatus = "closed"   // takes none; reopen it to take them again
	PaymentLinkExpired  PaymentLinkStatus = "expired"  // past ExpiresAt; final
	PaymentLinkCanceled PaymentLinkStatus = "canceled" // canceled before any payment; final
)

// CheckoutTemplate is the layout of the payer's page.
type CheckoutTemplate string

const (
	CheckoutClassic CheckoutTemplate = "classic" // details, pay and done as steps
	CheckoutExpress CheckoutTemplate = "express" // one screen, methods as tabs, a single Pay button
	CheckoutSupport CheckoutTemplate = "support" // a support (tip) page; needs Support
)

// CreatePaymentLinkParams is the body of PaymentLinks.Create. Only Name is required.
type CreatePaymentLinkParams struct {
	// Name is what the payer sees the link is for: 1 to 120 characters.
	Name string `json:"name"`
	// Amount is what every payer pays: positive, at most 2 decimals, in IDR,
	// or in USD, MYR or SGD for a link paid by card, which is charged exactly
	// that while you receive rupiah. Nil lets the payer enter the amount, in IDR.
	Amount *MoneyInput `json:"amount,omitempty"`
	// Instruments limits what the payer may choose ("BCA", "QRIS", "GOPAY").
	// Empty offers every instrument the project has.
	Instruments []string `json:"instruments,omitempty"`
	// SuccessRedirectURL is your https page for a payer who paid.
	SuccessRedirectURL string `json:"successRedirectUrl,omitempty"`
	// ExpiresAt is when the link stops taking payments. Nil never expires.
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	// Description is shown under the name: at most 500 characters, one line.
	Description string `json:"description,omitempty"`
	// MaxPayments is how many paid payments the link takes (1 to 1,000,000).
	// 0 leaves it unlimited.
	MaxPayments int `json:"maxPayments,omitempty"`
	// RequiredPayerFields lists the details a payer must give: "name", "email", "phone".
	RequiredPayerFields []string `json:"requiredPayerFields,omitempty"`
	// ExpiredRedirectURL is your https page for a payer who opens an expired link.
	ExpiredRedirectURL string `json:"expiredRedirectUrl,omitempty"`
	// CheckoutTemplate picks the payer's page layout. Empty is the default.
	CheckoutTemplate CheckoutTemplate `json:"checkoutTemplate,omitempty"`
	// Support configures a support page; required with CheckoutSupport, refused otherwise.
	Support *CreatePaymentLinkSupport `json:"support,omitempty"`
	// Reference is your own order number, unique in the project (at most 100
	// characters). Every payment through the link carries it.
	Reference string `json:"reference,omitempty"`
	// CustomFields are up to 3 questions the pay page asks every payer,
	// besides name, email and phone; the answers come back on the payment
	// as Payer.CustomFields. Never ask for an ID number, card or bank
	// details, a password, health or religion: such a label is refused.
	CustomFields []CustomFieldInput `json:"customFields,omitempty"`
	// Items are the products the link sells, at most 100. The link's amount
	// is then their total: leave Amount nil, or send the total you expect.
	Items []PaymentLinkItemInput `json:"items,omitempty"`
}

// PaymentLinkItemInput is one product of yours to put on a new link and how
// many, 1 to 999.
type PaymentLinkItemInput struct {
	ProductID string `json:"productId"` // prd_…, from the dashboard's Products page
	Quantity  int    `json:"quantity"`
}

// PaymentLinkItem is one product a link sells, at the name and price it had
// when the link was made.
type PaymentLinkItem struct {
	Name      string `json:"name"`
	Quantity  int    `json:"quantity"`
	UnitPrice *Money `json:"unitPrice"`
	Amount    *Money `json:"amount"` // UnitPrice times Quantity
}

// CustomFieldType is how a question is answered.
type CustomFieldType string

// Question types. A read may carry one this version does not know: treat it as text.
const (
	CustomFieldText     CustomFieldType = "text"     // up to 255 characters
	CustomFieldNumeric  CustomFieldType = "numeric"  // 1 to 20 digits
	CustomFieldDropdown CustomFieldType = "dropdown" // one of Options
)

// CustomFieldInput is one question as PaymentLinks.Create sends it.
type CustomFieldInput struct {
	// Key names the answer: a lowercase letter, then lowercase letters,
	// digits or "_", at most 40, unique on the link.
	Key string `json:"key,omitempty"`
	// Label is the question as the payer reads it: 1 to 50 characters.
	Label string `json:"label"`
	// Type is text when empty.
	Type CustomFieldType `json:"type,omitempty"`
	// Required makes the payer answer before paying.
	Required bool `json:"required,omitempty"`
	// Options are a dropdown's 1 to 20 choices (at most 100 characters each); none for other types.
	Options []string `json:"options,omitempty"`
}

// CustomField is one question a payment link asks.
type CustomField struct {
	Key      string          `json:"key"`
	Label    string          `json:"label"`
	Type     CustomFieldType `json:"type"`
	Required bool            `json:"required"`
	Options  []string        `json:"options"`
}

// PayerCustomField is a payer's answer to one of the link's questions, with
// the label it was asked under.
type PayerCustomField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
}

// CreatePaymentLinkSupport configures a support page.
type CreatePaymentLinkSupport struct {
	Presets          []SupportPresetInput `json:"presets,omitempty"`
	MinAmount        *MoneyInput          `json:"minAmount"`
	MessageMaxLength *int                 `json:"messageMaxLength,omitempty"` // 0 hides the note box; nil means 200
}

// SupportPresetInput is one suggested amount on a support page.
type SupportPresetInput struct {
	Amount *MoneyInput `json:"amount"`
	Label  string      `json:"label,omitempty"`
}

// PaymentLink is a shareable link payers pay through.
type PaymentLink struct {
	ID                  string                  `json:"id"`
	Object              string                  `json:"object"`
	Name                string                  `json:"name"`
	Amount              *Money                  `json:"amount"` // nil: the payer enters it
	Status              PaymentLinkStatus       `json:"status"`
	Instruments         []string                `json:"instruments"`
	SuccessRedirectURL  string                  `json:"successRedirectUrl"`
	URL                 string                  `json:"url"` // share this with payers
	PaidCount           int                     `json:"paidCount"`
	CreatedAt           *time.Time              `json:"createdAt"`
	ExpiresAt           *time.Time              `json:"expiresAt"`
	Description         string                  `json:"description"`
	MaxPayments         int                     `json:"maxPayments"`
	RequiredPayerFields []string                `json:"requiredPayerFields"`
	ExpiredRedirectURL  string                  `json:"expiredRedirectUrl"`
	FeeBearer           string                  `json:"feeBearer"`
	PlatformFee         *PaymentLinkPlatformFee `json:"platformFee"`
	CheckoutTemplate    CheckoutTemplate        `json:"checkoutTemplate"`
	Support             *PaymentLinkSupport     `json:"support"`
	Source              string                  `json:"source"` // payment_link or subscription_invoice
	Invoice             *PaymentLinkInvoice     `json:"invoice"`
	Reference           string                  `json:"reference"`
	CustomFields        []CustomField           `json:"customFields"` // the questions it asks; empty for none
	Items               []PaymentLinkItem       `json:"items"`        // its products; always empty in a list, so Retrieve the link to read them

	LastResponse *Response `json:"-"`
}

// PaymentLinkPlatformFee is the fee a platform takes on its client's link.
type PaymentLinkPlatformFee struct {
	Amount *Money `json:"amount"`
	Rate   string `json:"rate"`
}

// PaymentLinkSupport is a support page's settings.
type PaymentLinkSupport struct {
	Presets          []SupportPreset `json:"presets"`
	MinAmount        *Money          `json:"minAmount"`
	MessageMaxLength int             `json:"messageMaxLength"`
}

// SupportPreset is one suggested amount on a support page.
type SupportPreset struct {
	Amount *Money `json:"amount"`
	Label  string `json:"label"`
}

// PaymentLinkInvoice is the subscription invoice a link was made for.
type PaymentLinkInvoice struct {
	ID             string     `json:"id"`
	SubscriptionID string     `json:"subscriptionId"`
	Status         string     `json:"status"`
	PeriodStart    *time.Time `json:"periodStart"`
	PeriodEnd      *time.Time `json:"periodEnd"`
}

// PaymentLinkList is one page of payment links, newest first.
type PaymentLinkList struct {
	Object     string         `json:"object"`
	Data       []*PaymentLink `json:"data"`
	HasMore    bool           `json:"hasMore"`
	NextCursor string         `json:"nextCursor"`

	LastResponse *Response `json:"-"`
}

// ListPaymentLinksParams filters PaymentLinks.List. Every field is optional.
type ListPaymentLinksParams struct {
	Status      PaymentLinkStatus // active, closed or expired
	CreatedFrom string            // RFC 3339 time, inclusive
	CreatedTo   string            // RFC 3339 time, exclusive
	Limit       int               // page size, at most 100; 0 means 20
	Cursor      string            // NextCursor of the previous page
	Source      string            // payment_link or subscription_invoice
}

// SearchPaymentLinksParams is the body of PaymentLinks.Search.
type SearchPaymentLinksParams struct {
	// Query is part of a link's name (case ignored), a whole Reference, or a whole pl_ id.
	Query  string            `json:"query"`
	Status PaymentLinkStatus `json:"status,omitempty"`
	Limit  int               `json:"limit,omitempty"`
	Cursor string            `json:"cursor,omitempty"`
	Source string            `json:"source,omitempty"`
}

// ---- Payments ----

// PaymentStatus is where a payment is in its life.
type PaymentStatus string

const (
	PaymentPending PaymentStatus = "pending"
	PaymentPaid    PaymentStatus = "paid"
	PaymentExpired PaymentStatus = "expired"
)

// Payment is money a payer owes or paid.
type Payment struct {
	ID     string `json:"id"`
	Object string `json:"object"`
	// Reference is the payment's own reference.
	Reference string `json:"reference"`
	// Amount is what the payer was asked to pay.
	Amount *Money `json:"amount"`
	// AmountReceived is what the payment actually collected: 0 until paid.
	AmountReceived *Money            `json:"amountReceived"`
	AmountRefunded *Money            `json:"amountRefunded"`
	Status         PaymentStatus     `json:"status"`
	CaptureMethod  string            `json:"captureMethod"`
	Description    string            `json:"description"`
	Payer          *Payer            `json:"payer"`
	Metadata       map[string]string `json:"metadata"`
	LatestAttempt  *PaymentAttempt   `json:"latestAttempt"`
	Fees           []Fee             `json:"fees"`
	Net            *Money            `json:"net"`
	Settlement     *Settlement       `json:"settlement"`
	Disputes       []DisputeSummary  `json:"disputes"`
	// PaymentLink is the pl_ id the payment was made through, if any.
	PaymentLink string     `json:"paymentLink"`
	CreatedAt   *time.Time `json:"createdAt"`
	PaidAt      *time.Time `json:"paidAt"`
	ExpiresAt   *time.Time `json:"expiresAt"`
	PlatformFee *Money     `json:"platformFee"`
	FeeBearer   string     `json:"feeBearer"`
	// PaymentLinkReference is the Reference (your order number) of its link.
	PaymentLinkReference string `json:"paymentLinkReference"`

	LastResponse *Response `json:"-"`
}

// Payer holds the details a payer gave.
type Payer struct {
	Name         string             `json:"name"`
	Email        string             `json:"email"`
	Phone        string             `json:"phone"`
	Message      string             `json:"message"`
	CustomFields []PayerCustomField `json:"customFields"` // answers to the link's questions, in its order
}

// PaymentAttempt is one try to collect a payment.
type PaymentAttempt struct {
	ID            string         `json:"id"`
	Object        string         `json:"object"`
	Payment       string         `json:"payment"`
	Status        string         `json:"status"`
	PaymentMethod *PaymentMethod `json:"paymentMethod"`
	Charge        *Money         `json:"charge"`
	NextAction    *NextAction    `json:"nextAction"`
	Failure       *Failure       `json:"failure"`
	CreatedAt     *time.Time     `json:"createdAt"`
	ExpiresAt     *time.Time     `json:"expiresAt"`
}

// PaymentMethod is how an attempt is paid.
type PaymentMethod struct {
	Type       string `json:"type"`
	Instrument string `json:"instrument"`
	VA         *struct {
		Bank string `json:"bank"`
	} `json:"va"`
	QRIS    *struct{} `json:"qris"`
	Ewallet *struct {
		Provider string `json:"provider"`
	} `json:"ewallet"`
	Card *struct {
		Wallet string `json:"wallet"`
	} `json:"card"`
}

// NextAction is what the payer must do to finish an attempt.
type NextAction struct {
	Type      string `json:"type"`
	DisplayVA *struct {
		Bank       string `json:"bank"`
		Number     string `json:"number"`
		BillerCode string `json:"billerCode"`
	} `json:"displayVa"`
	DisplayQR *struct {
		Data            string `json:"data"`
		ImageURL        string `json:"imageUrl"`
		InstructionsURL string `json:"instructionsUrl"`
	} `json:"displayQr"`
	Redirect *struct {
		URL string `json:"url"`
	} `json:"redirect"`
	OpenApp *struct {
		URL string `json:"url"`
	} `json:"openApp"`
	// DisplayPaymentCode is a code the payer shows at a store's till.
	DisplayPaymentCode *struct {
		Store string `json:"store"` // ALFAMART or INDOMARET; accept others
		Code  string `json:"code"`
	} `json:"displayPaymentCode"`
}

// Failure says why something failed.
type Failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Fee is one fee taken from a payment or payout.
type Fee struct {
	Type   string `json:"type"`
	Amount *Money `json:"amount"`
}

// Settlement is when a payment's money reaches the balance. Status is
// processing (the payment channel is still settling it), awaiting_funds (the
// channel settled it and the money is on its way to the bank; no DueAt yet,
// not withdrawable), pending (waiting for DueAt) or settled; accept a value
// you do not know yet.
type Settlement struct {
	Status    string     `json:"status"`
	DueAt     *time.Time `json:"dueAt"`
	SettledAt *time.Time `json:"settledAt"`
}

// DisputeSummary is a dispute as a payment lists it.
type DisputeSummary struct {
	ID         string     `json:"id"`
	Object     string     `json:"object"`
	Type       string     `json:"type"`
	Status     string     `json:"status"`
	Amount     *Money     `json:"amount"`
	OpenedAt   *time.Time `json:"openedAt"`
	ResolvedAt *time.Time `json:"resolvedAt"`
}

// Dispute is a payer's challenge of a payment, as dispute.* events carry it.
type Dispute struct {
	ID              string     `json:"id"`
	Object          string     `json:"object"`
	Payment         string     `json:"payment"`
	Type            string     `json:"type"`
	Status          string     `json:"status"`
	Amount          *Money     `json:"amount"`
	FrozenAmount    *Money     `json:"frozenAmount"`
	ShortfallAmount *Money     `json:"shortfallAmount"`
	OpenedAt        *time.Time `json:"openedAt"`
	ResolvedAt      *time.Time `json:"resolvedAt"`
}

// ---- Payouts ----

// CreatePayoutParams is the body of Payouts.Create. Every payout is approved
// by a second person at Zeny before it is sent.
type CreatePayoutParams struct {
	// Reference is your own id, unique in the project: 1 to 64 printable
	// ASCII characters. Reusing it answers 409 duplicate_reference.
	Reference string `json:"reference"`
	// Beneficiary is the saved beneficiary to pay (ben_…).
	Beneficiary string      `json:"beneficiary"`
	Amount      *MoneyInput `json:"amount"`
	// Description is your own note, at most 255 characters.
	Description string `json:"description,omitempty"`
}

// Payout is money paid out of the disbursement balance to a bank account or e-wallet.
type Payout struct {
	ID          string       `json:"id"`
	Object      string       `json:"object"`
	Reference   string       `json:"reference"`
	Amount      *Money       `json:"amount"`
	Fees        []Fee        `json:"fees"`
	Net         *Money       `json:"net"`
	Debit       *Money       `json:"debit"` // what was reserved from the balance
	Beneficiary string       `json:"beneficiary"`
	Destination *Destination `json:"destination"`
	Status      string       `json:"status"`
	Failure     *Failure     `json:"failure"`
	Description string       `json:"description"`
	CreatedAt   *time.Time   `json:"createdAt"`
	PaidAt      *time.Time   `json:"paidAt"`
	Type        string       `json:"type"`

	LastResponse *Response `json:"-"`
}

// Destination is where a payout goes, with the account number masked.
type Destination struct {
	Type        string `json:"type"`
	HolderName  string `json:"holderName"`
	BankAccount *struct {
		Bank               string `json:"bank"`
		AccountNumberLast4 string `json:"accountNumberLast4"`
	} `json:"bankAccount"`
	Ewallet *struct {
		Provider           string `json:"provider"`
		AccountNumberLast4 string `json:"accountNumberLast4"`
	} `json:"ewallet"`
}

// ---- Test funds ----

// CreateDisbursementFundingParams is the body of DisbursementFundings.Create.
type CreateDisbursementFundingParams struct {
	// Amount is what must arrive in the disbursement balance, in IDR.
	Amount *MoneyInput `json:"amount"`
	// ExpectedTotal is the quote's Total. A fee that changed since is
	// refused, never charged.
	ExpectedTotal *MoneyInput `json:"expectedTotal"`
}

// DisbursementFundingQuote is what moving an amount to the disbursement
// balance costs now.
type DisbursementFundingQuote struct {
	Object string `json:"object"`
	Amount *Money `json:"amount"` // what arrives in the disbursement balance
	Fee    *Money `json:"fee"`    // tax included; the same as a withdrawal's
	Total  *Money `json:"total"`  // Amount plus Fee; send it back as ExpectedTotal
	// Available is the available balance now, and Covered whether it covers Total.
	Available *Money `json:"available"`
	Covered   bool   `json:"covered"`

	LastResponse *Response `json:"-"`
}

// DisbursementFunding is a booked move from the available balance to the
// disbursement balance.
type DisbursementFunding struct {
	Object    string     `json:"object"`
	ID        string     `json:"id"` // bmv_…
	Amount    *Money     `json:"amount"`
	Fee       *Money     `json:"fee"`
	Total     *Money     `json:"total"` // what left the available balance
	CreatedAt *time.Time `json:"createdAt"`

	LastResponse *Response `json:"-"`
}

// CreateTestFundsParams is the body of TestFunds.Create.
type CreateTestFundsParams struct {
	Amount *MoneyInput `json:"amount"`
}

// TestFunds is a Sandbox credit to the balance.
type TestFunds struct {
	ID        string     `json:"id"`
	Object    string     `json:"object"`
	Amount    *Money     `json:"amount"`
	CreatedAt *time.Time `json:"createdAt"`

	LastResponse *Response `json:"-"`
}

// ---- Webhook events ----

// Event types the contract documents. The API may add more: skip a type you do not know.
const (
	EventPaymentPaid               = "payment.paid"
	EventPaymentExpired            = "payment.expired"
	EventPaymentAttemptFailed      = "payment_attempt.failed"
	EventPayoutPaid                = "payout.paid"
	EventPayoutFailed              = "payout.failed"
	EventPayoutCanceled            = "payout.canceled"
	EventPayoutRejected            = "payout.rejected"
	EventDisputeOpened             = "dispute.opened"
	EventDisputeClosed             = "dispute.closed"
	EventRefundSucceeded           = "refund.succeeded"
	EventRefundFailed              = "refund.failed"
	EventRefundRejected            = "refund.rejected"
	EventInvoiceCreated            = "invoice.created"
	EventInvoicePaid               = "invoice.paid"
	EventInvoicePaymentFailed      = "invoice.payment_failed"
	EventInvoiceUncollectible      = "invoice.uncollectible"
	EventSubscriptionActivated     = "subscription.activated"
	EventSubscriptionCanceled      = "subscription.canceled"
	EventSubscriptionPastDue       = "subscription.past_due"
	EventSubscriptionUnpaid        = "subscription.unpaid"
	EventSubBusinessVerified       = "sub_business.verified"
	EventSubBusinessRejected       = "sub_business.rejected"
	EventSubBusinessActionRequired = "sub_business.action_required"
	EventWebhookTest               = "webhook.test"
	EventWebhookSignatureCheck     = "webhook.signature_check"
)

// Event is a verified webhook event. Data.Object holds the object the event
// is about as raw JSON; decode it with the helper for its type (Payment,
// Payout, PaymentAttempt, Dispute) or with json.Unmarshal.
type Event struct {
	ID              string    `json:"id"`
	Object          string    `json:"object"`
	Type            string    `json:"type"`
	APIVersion      string    `json:"apiVersion"`
	CreatedAt       time.Time `json:"createdAt"`
	Mode            Mode      `json:"mode"` // live or test
	ResourceVersion int64     `json:"resourceVersion"`
	Data            struct {
		Object json.RawMessage `json:"object"`
	} `json:"data"`
}

// Payment decodes the object of a payment.* event.
func (e *Event) Payment() (*Payment, error) { return decodeObject[Payment](e) }

// PaymentAttempt decodes the object of a payment_attempt.* event.
func (e *Event) PaymentAttempt() (*PaymentAttempt, error) { return decodeObject[PaymentAttempt](e) }

// Payout decodes the object of a payout.* event.
func (e *Event) Payout() (*Payout, error) { return decodeObject[Payout](e) }

// Dispute decodes the object of a dispute.* event.
func (e *Event) Dispute() (*Dispute, error) { return decodeObject[Dispute](e) }

func decodeObject[T any](e *Event) (*T, error) {
	var v T
	if err := json.Unmarshal(e.Data.Object, &v); err != nil {
		return nil, &Error{Type: "api_error", Code: "invalid_payload", Message: "The event object does not decode as " + e.Type + ": " + err.Error()}
	}
	return &v, nil
}

// ---- Balance ----

// Balance is a business's money in IDR, each part as Zeny's ledger holds it.
type Balance struct {
	Object string `json:"object"`
	// Available is the money from your payments that you may withdraw, or
	// move to Disbursement, now.
	Available *Money `json:"available"`
	// Disbursement is what payouts are paid from. A requested payout has
	// already left it.
	Disbursement *Money `json:"disbursement"`
	// Pending is paid money not available yet: Processing, plus
	// AwaitingFunds, plus settled money waiting for its release time (the
	// earliest is NextSettlementAt).
	Pending *Money `json:"pending"`
	// Processing is the part of Pending whose settlement by the payment
	// channel is still in progress; it has no release date yet.
	Processing *Money `json:"processing"`
	// AwaitingFunds is the part of Pending the channel has settled whose
	// money is still on its way to the bank (payments from abroad).
	AwaitingFunds *Money `json:"awaitingFunds"`
	// Reserved is what requested payouts hold until they are sent or released.
	Reserved *Money `json:"reserved"`
	// NextSettlementAt is when the next part of Pending becomes available;
	// nil while no part has a release time yet.
	NextSettlementAt *time.Time `json:"nextSettlementAt"`
	// PendingIsCeiling is true while Pending is the most that can become
	// available rather than a fixed amount (payments in another currency).
	PendingIsCeiling bool `json:"pendingIsCeiling"`
	// Crypto holds one balance per coin, each in its coin. Empty when none.
	Crypto []*CryptoBalance `json:"crypto"`

	LastResponse *Response `json:"-"`
}

// CryptoBalance is the balance in one coin.
type CryptoBalance struct {
	Available *Money `json:"available"` // may be converted now
	Reserved  *Money `json:"reserved"`  // held by conversions in progress
}

// BalanceTransactionType is what moved the money. The API may add more:
// show one you do not know as a plain movement.
type BalanceTransactionType string

const (
	BalanceTransactionSettlement     BalanceTransactionType = "settlement"
	BalanceTransactionPayout         BalanceTransactionType = "payout"
	BalanceTransactionReversal       BalanceTransactionType = "reversal"
	BalanceTransactionDisputeHold    BalanceTransactionType = "dispute_hold"
	BalanceTransactionDisputeRelease BalanceTransactionType = "dispute_release"
	BalanceTransactionDisputeLoss    BalanceTransactionType = "dispute_loss"
	BalanceTransactionTransfer       BalanceTransactionType = "transfer"
	BalanceTransactionPayment        BalanceTransactionType = "payment"
	BalanceTransactionRefund         BalanceTransactionType = "refund"
	BalanceTransactionConversion     BalanceTransactionType = "conversion"
	BalanceTransactionTestFunds      BalanceTransactionType = "test_funds"
	BalanceTransactionTopup          BalanceTransactionType = "topup"
	BalanceTransactionAdjustment     BalanceTransactionType = "adjustment"
)

// BalanceName picks which balance's movements are listed.
type BalanceName string

// The balances that list their movements.
const (
	BalanceAvailable    BalanceName = "available"
	BalanceDisbursement BalanceName = "disbursement"
)

// BalanceTransaction is one movement of the available or the disbursement balance.
type BalanceTransaction struct {
	ID     string                 `json:"id"` // txn_…
	Object string                 `json:"object"`
	Type   BalanceTransactionType `json:"type"`
	// Amount is signed: positive in, negative out.
	Amount *Money `json:"amount"`
	// BalanceAfter is what this movement left in the balance listed.
	BalanceAfter *Money `json:"balanceAfter"`
	// Fee is the fee inside Amount of a move to the disbursement balance; nil
	// for any other movement.
	Fee *Money `json:"fee"`
	// SourceID is the object behind the movement (po_…, dsp_…, stl_…), or "".
	SourceID    string     `json:"sourceId"`
	Description string     `json:"description"`
	CreatedAt   *time.Time `json:"createdAt"`
}

// BalanceTransactionList is one page of balance transactions, newest first.
type BalanceTransactionList struct {
	Object     string                `json:"object"`
	Data       []*BalanceTransaction `json:"data"`
	HasMore    bool                  `json:"hasMore"`
	NextCursor string                `json:"nextCursor"`

	LastResponse *Response `json:"-"`
}

// ListBalanceTransactionsParams filters Balance.ListTransactions. Every field is optional.
type ListBalanceTransactionsParams struct {
	Balance     BalanceName            // empty means BalanceAvailable
	Type        BalanceTransactionType // one type only; empty for every type
	CreatedFrom string                 // RFC 3339 time, inclusive
	CreatedTo   string                 // RFC 3339 time, exclusive
	Limit       int                    // page size, at most 100; 0 means 20
	Cursor      string                 // NextCursor of the previous page
}
