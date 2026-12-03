package anypay

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// PaymentRequestsService wraps the app-scoped payment request routes. Get it
// from Client.PaymentRequests. Every call needs an app token (WithAppToken).
type PaymentRequestsService struct{ c *Client }

// PaymentTemplate is one coin the payer may choose, with its outputs.
type PaymentTemplate struct {
	Currency string                  `json:"currency"`
	Chain    string                  `json:"chain,omitempty"`
	To       []PaymentTemplateOutput `json:"to"`
}

// PaymentTemplateOutput is one output: pay Amount (in Currency) to Address.
type PaymentTemplateOutput struct {
	Address string  `json:"address"`
	Amount  Decimal `json:"amount"`
	// Currency is the denomination of Amount, for example USD. Empty means
	// the template currency.
	Currency string `json:"currency,omitempty"`
}

// PaymentRequestOptions are the optional settings of a payment request.
type PaymentRequestOptions struct {
	// WebhookURL is sent as options.webhook and RedirectURL as
	// options.redirect (spec decision D3). The spec notes that the server
	// does not store these two today (x-anypay-compat on createPaymentRequest).
	WebhookURL  string `json:"webhook,omitempty"`
	RedirectURL string `json:"redirect,omitempty"`
	// Secret is stored on the invoice. Nothing signs with it today.
	Secret       string         `json:"secret,omitempty"`
	Metadata     map[string]any `json:"metadata,omitempty"`
	FeeRateLevel string         `json:"fee_rate_level,omitempty"`
	FeeRate      *float64       `json:"fee_rate,omitempty"`
	Fee          *float64       `json:"fee,omitempty"`
}

// CreatePaymentRequestParams is the body of POST /r.
type CreatePaymentRequestParams struct {
	// Template has one entry per coin; it is always sent as an array.
	Template []PaymentTemplate      `json:"template"`
	Options  *PaymentRequestOptions `json:"options,omitempty"`
}

// PaymentRequest is the stored payment request the server returns.
type PaymentRequest struct {
	ID         int64             `json:"id"`
	AppID      int64             `json:"app_id"`
	Template   []json.RawMessage `json:"template"`
	InvoiceUID string            `json:"invoice_uid"`
	URI        string            `json:"uri"`
	WebpageURL string            `json:"webpage_url,omitempty"`
	Status     string            `json:"status"`
	CreatedAt  *time.Time        `json:"createdAt,omitempty"`
	UpdatedAt  *time.Time        `json:"updatedAt,omitempty"`
	// Raw is the body exactly as the server sent it.
	Raw json.RawMessage `json:"-"`
}

// Create creates a payment request and its invoice (POST /r, operation
// createPaymentRequest, app token).
func (s *PaymentRequestsService) Create(ctx context.Context, p CreatePaymentRequestParams) (*PaymentRequest, error) {
	var out PaymentRequest
	resp, err := s.c.call(ctx, Request{Method: http.MethodPost, Path: "/r", Auth: AuthAppToken, Body: p}, &out)
	if err != nil {
		return nil, err
	}
	out.Raw = resp.Body
	return &out, nil
}

// Cancel cancels the invoice of a payment request made by the same app
// (DELETE /r/{uid}, operation cancelPaymentRequest, app token). The spec notes
// that another app's invoice gives a 400, not a 403.
func (s *PaymentRequestsService) Cancel(ctx context.Context, uid string) error {
	_, err := s.c.call(ctx, Request{Method: http.MethodDelete, Path: "/r/" + pathEscape(uid), Auth: AuthAppToken}, nil)
	return err
}
