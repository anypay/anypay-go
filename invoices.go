package anypay

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// InvoicesService wraps the invoice routes. Get it from Client.Invoices.
type InvoicesService struct{ c *Client }

// CreateInvoiceParams is the body of createInvoice (OpenAPI
// CreateInvoiceRequest). Only Amount is required.
type CreateInvoiceParams struct {
	// Amount in Currency. Sent as a decimal string.
	Amount Decimal `json:"amount"`
	// Currency is the denomination, for example USD. Empty uses the account's.
	Currency    string `json:"currency,omitempty"`
	RedirectURL string `json:"redirect_url,omitempty"`
	WebhookURL  string `json:"webhook_url,omitempty"`
	// WordpressSiteURL is set by the WooCommerce plugin.
	WordpressSiteURL string `json:"wordpress_site_url,omitempty"`
	Memo             string `json:"memo,omitempty"`
	// Email is the payer's email. Personal data: send it only when needed.
	Email string `json:"email,omitempty"`
	// ExternalID is the merchant's own reference, for example an order id.
	ExternalID string `json:"external_id,omitempty"`
	BusinessID string `json:"business_id,omitempty"`
	LocationID string `json:"location_id,omitempty"`
	RegisterID string `json:"register_id,omitempty"`
	// RequiredFeeRate is one of fastestFee, halfHourFee, hourFee, economyFee,
	// minimumFee.
	RequiredFeeRate string `json:"required_fee_rate,omitempty"`
}

// Invoice is an invoice as the REST API returns it. Fields the server sends
// but the contract does not list are in Raw.
type Invoice struct {
	UID    string `json:"uid"`
	Status string `json:"status"`
	// Amount is in Currency (the invoice's denomination).
	Amount   Decimal `json:"amount"`
	Currency string  `json:"currency"`
	// URI is the server's payment URI. It may use a coin scheme; PaymentURI
	// builds the canonical pay: form.
	URI         string     `json:"uri,omitempty"`
	ExternalID  *string    `json:"external_id,omitempty"`
	RedirectURL string     `json:"redirect_url,omitempty"`
	CreatedAt   *time.Time `json:"createdAt,omitempty"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	// Hash is the payment transaction id once paid. Events call it txid.
	Hash           string            `json:"hash,omitempty"`
	PaymentOptions []PaymentOption   `json:"payment_options,omitempty"`
	Notes          []json.RawMessage `json:"notes,omitempty"`

	// Payment is the optional `payment` object next to the invoice in
	// Invoices.Get. Its shape is not settled in the spec.
	Payment json.RawMessage `json:"-"`
	// Raw is the invoice object exactly as the server sent it.
	Raw json.RawMessage `json:"-"`
}

// PaymentOption is one way to pay an invoice (OpenAPI PaymentOption).
type PaymentOption struct {
	Time         *time.Time           `json:"time,omitempty"`
	Expires      *time.Time           `json:"expires,omitempty"`
	Memo         *string              `json:"memo,omitempty"`
	PaymentURL   string               `json:"paymentUrl,omitempty"`
	PaymentID    string               `json:"paymentId,omitempty"`
	Chain        string               `json:"chain,omitempty"`
	Currency     string               `json:"currency,omitempty"`
	Network      string               `json:"network,omitempty"`
	Instructions []PaymentInstruction `json:"instructions,omitempty"`

	// URI and Amount are set only by the deprecated POST /invoices route
	// (Invoices.CreateLegacy), whose options are {uri, chain, currency, amount}.
	URI    string   `json:"uri,omitempty"`
	Amount *Decimal `json:"amount,omitempty"`
}

// PaymentInstruction is one transaction the payer must make.
type PaymentInstruction struct {
	Type            string          `json:"type,omitempty"`
	RequiredFeeRate *Decimal        `json:"requiredFeeRate,omitempty"`
	Outputs         []PaymentOutput `json:"outputs"`
}

// PaymentOutput is one output of a payment instruction.
type PaymentOutput struct {
	Address string `json:"address,omitempty"`
	Script  string `json:"script,omitempty"`
	// Amount is in the coin's smallest unit (satoshis and similar).
	Amount Decimal `json:"amount"`
}

// UnmarshalJSON keeps the raw object in Raw.
func (inv *Invoice) UnmarshalJSON(b []byte) error {
	type plain Invoice
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*inv = Invoice(p)
	inv.Raw = append(json.RawMessage(nil), b...)
	return nil
}

// Create creates an invoice with the account access token
// (POST /api/v1/invoices, operation createInvoice).
func (s *InvoicesService) Create(ctx context.Context, p CreateInvoiceParams) (*Invoice, error) {
	var out struct {
		Invoice Invoice `json:"invoice"`
		UID     string  `json:"uid"`
	}
	if _, err := s.c.call(ctx, Request{Method: http.MethodPost, Path: "/api/v1/invoices", Auth: AuthAccessToken, Body: p}, &out); err != nil {
		return nil, err
	}
	if out.Invoice.UID == "" {
		out.Invoice.UID = out.UID
	}
	return &out.Invoice, nil
}

// CreateLegacy creates an invoice on the deprecated v0 route POST /invoices
// (operation createInvoiceDeprecated), which older clients use. Its payment
// options carry only uri, chain, currency and amount. Prefer Create.
func (s *InvoicesService) CreateLegacy(ctx context.Context, p CreateInvoiceParams) (*Invoice, error) {
	var out struct {
		Invoice Invoice `json:"invoice"`
		UID     string  `json:"uid"`
	}
	if _, err := s.c.call(ctx, Request{Method: http.MethodPost, Path: "/invoices", Auth: AuthAccessToken, Body: p}, &out); err != nil {
		return nil, err
	}
	if out.Invoice.UID == "" {
		out.Invoice.UID = out.UID
	}
	return &out.Invoice, nil
}

// Get reads an invoice by uid (GET /api/v1/invoices/{uid}, operation
// getInvoice). It needs no credentials. The server answers an unknown uid with
// a 500; Get reports that as an *APIError matching ErrNotFound.
//
// Webhooks are not signed: before acting on a webhook, re-read the invoice
// with Get and trust its status, not the posted body.
func (s *InvoicesService) Get(ctx context.Context, uid string) (*Invoice, error) {
	var out struct {
		Invoice Invoice         `json:"invoice"`
		Payment json.RawMessage `json:"payment"`
	}
	_, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/api/v1/invoices/" + pathEscape(uid)}, &out)
	if err != nil {
		var ae *APIError
		if errors.As(err, &ae) && ae.StatusCode == http.StatusInternalServerError {
			ae.kind = ErrNotFound
		}
		return nil, err
	}
	if len(out.Payment) > 0 && string(out.Payment) != "null" {
		out.Invoice.Payment = out.Payment
	}
	return &out.Invoice, nil
}

// ListInvoicesParams filters Invoices.List. Zero values are not sent.
type ListInvoicesParams struct {
	// Limit is the page size; the server default is 100.
	Limit  int
	Offset int
	// CreatedFrom keeps invoices created at or after this time.
	CreatedFrom time.Time
	// CreatedBefore keeps invoices created before this time. The server
	// ignores CreatedFrom when both are set (see the spec).
	CreatedBefore time.Time
}

// InvoiceSummary is a listed invoice row.
type InvoiceSummary struct {
	UID        string     `json:"uid"`
	Status     string     `json:"status"`
	Amount     *Decimal   `json:"amount,omitempty"`
	Currency   string     `json:"currency,omitempty"`
	ExternalID *string    `json:"external_id,omitempty"`
	Hash       *string    `json:"hash,omitempty"`
	CreatedAt  *time.Time `json:"createdAt,omitempty"`
	// Raw is the row exactly as the server sent it.
	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON keeps the raw row in Raw.
func (s *InvoiceSummary) UnmarshalJSON(b []byte) error {
	type plain InvoiceSummary
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*s = InvoiceSummary(p)
	s.Raw = append(json.RawMessage(nil), b...)
	return nil
}

// List lists invoices (GET /invoices, operation listInvoices, access token).
// The spec flags that account scoping of this route is not confirmed in the
// server; do not rely on it returning only your invoices.
func (s *InvoicesService) List(ctx context.Context, p ListInvoicesParams) ([]InvoiceSummary, error) {
	q := url.Values{}
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	if p.Offset > 0 {
		q.Set("offset", strconv.Itoa(p.Offset))
	}
	if !p.CreatedFrom.IsZero() {
		q.Set("start_date_created", p.CreatedFrom.UTC().Format(time.RFC3339))
	}
	if !p.CreatedBefore.IsZero() {
		q.Set("end_date_created", p.CreatedBefore.UTC().Format(time.RFC3339))
	}
	var out struct {
		Invoices []InvoiceSummary `json:"invoices"`
	}
	if _, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/invoices", Auth: AuthAccessToken, Query: q}, &out); err != nil {
		return nil, err
	}
	return out.Invoices, nil
}

// CancelledInvoice is the answer to Invoices.Cancel.
type CancelledInvoice struct {
	UID       string `json:"uid"`
	AccountID int64  `json:"account_id"`
	Status    string `json:"status"`
	// Raw is the body exactly as the server sent it.
	Raw json.RawMessage `json:"-"`
}

// Cancel cancels an unpaid invoice of the account (DELETE /invoices/{uid},
// operation cancelInvoice, access token). An unknown uid matches ErrNotFound.
// The server answers a second cancel with a 500; Cancel then re-reads the
// invoice and, if it is cancelled, returns an error matching
// ErrAlreadyCancelled (as the spec asks).
func (s *InvoicesService) Cancel(ctx context.Context, uid string) (*CancelledInvoice, error) {
	var out CancelledInvoice
	resp, err := s.c.call(ctx, Request{Method: http.MethodDelete, Path: "/invoices/" + pathEscape(uid), Auth: AuthAccessToken}, &out)
	if err != nil {
		var ae *APIError
		if errors.As(err, &ae) && ae.StatusCode == http.StatusInternalServerError {
			if inv, gerr := s.Get(ctx, uid); gerr == nil && inv.Status == "cancelled" {
				ae.kind = ErrAlreadyCancelled
			}
		}
		return nil, err
	}
	out.Raw = resp.Body
	return &out, nil
}

// AddNote adds a note to an invoice (POST /invoices/{uid}/notes, operation
// createInvoiceNote, access token). The response shape is not settled in the
// spec and is returned raw.
func (s *InvoicesService) AddNote(ctx context.Context, uid, note string) (json.RawMessage, error) {
	var out json.RawMessage
	_, err := s.c.call(ctx, Request{
		Method: http.MethodPost, Path: "/invoices/" + pathEscape(uid) + "/notes", Auth: AuthAccessToken,
		Body: map[string]string{"note": note},
	}, &out)
	return out, err
}

// ConfirmResult is the answer to Invoices.Confirm.
type ConfirmResult struct {
	Success      bool            `json:"success"`
	Payment      json.RawMessage `json:"payment,omitempty"`
	Confirmation json.RawMessage `json:"confirmation,omitempty"`
}

// Confirm asks the server to check the invoice's payment confirmation now
// (GET /api/v1/invoices/{uid}/confirm, operation confirmInvoice, public). A
// failed check is a 500 *APIError with message "Failed to confirm invoice".
func (s *InvoicesService) Confirm(ctx context.Context, uid string) (*ConfirmResult, error) {
	var out ConfirmResult
	if _, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/api/v1/invoices/" + pathEscape(uid) + "/confirm"}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Payment returns the payment of an invoice (GET
// /v1/api/invoices/{uid}/payment, operation getInvoicePayment, JWT). The
// shape is not settled in the spec and is returned raw.
func (s *InvoicesService) Payment(ctx context.Context, uid string) (json.RawMessage, error) {
	var out json.RawMessage
	_, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/v1/api/invoices/" + pathEscape(uid) + "/payment", Auth: AuthJWT}, &out)
	return out, err
}

// PaymentOptions returns the invoice's payment options (GET
// /invoices/{uid}/payment_options, operation getInvoicePaymentOptions,
// public). The shape is not settled in the spec and is returned raw.
func (s *InvoicesService) PaymentOptions(ctx context.Context, uid string) (json.RawMessage, error) {
	var out json.RawMessage
	_, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/invoices/" + pathEscape(uid) + "/payment_options"}, &out)
	return out, err
}

// WalletPaymentOptions is the JSON Payment Protocol v2 answer of GET /i/{uid}.
type WalletPaymentOptions struct {
	Time    time.Time `json:"time"`
	Expires time.Time `json:"expires"`
	// Memo is the invoice memo. The server sends the string "null" for none.
	Memo           string                `json:"memo"`
	PaymentURL     string                `json:"paymentUrl"`
	PaymentID      string                `json:"paymentId"`
	PaymentOptions []WalletPaymentOption `json:"paymentOptions"`
}

// WalletPaymentOption is one coin a wallet can pay with.
type WalletPaymentOption struct {
	Currency string `json:"currency"`
	Chain    string `json:"chain"`
	Network  string `json:"network"`
	// EstimatedAmount is the sum of the outputs, in the smallest unit.
	EstimatedAmount Decimal  `json:"estimatedAmount"`
	RequiredFeeRate *Decimal `json:"requiredFeeRate,omitempty"`
	MinerFee        *Decimal `json:"minerFee,omitempty"`
	Decimals        *int     `json:"decimals,omitempty"`
	Selected        *bool    `json:"selected,omitempty"`
}

// WalletOptions lists the payment options a wallet sees (GET /i/{uid},
// operation listPaymentOptions, JSON Payment Protocol v2, public). Paid and
// cancelled invoices are a 400.
func (s *InvoicesService) WalletOptions(ctx context.Context, uid string) (*WalletPaymentOptions, error) {
	var out WalletPaymentOptions
	_, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/i/" + pathEscape(uid), Header: http.Header{
		"Accept":           {"application/payment-options"},
		"X-Paypro-Version": {"2"},
	}}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}
