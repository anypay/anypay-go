package anypay

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"
)

// WebhooksService wraps webhook delivery records. Get it from
// Client.Webhooks. Every call needs a JWT.
type WebhooksService struct{ c *Client }

// Webhook is a webhook delivery record.
type Webhook struct {
	ID           int64      `json:"id"`
	Type         *string    `json:"type,omitempty"`
	URL          *string    `json:"url,omitempty"`
	Status       *string    `json:"status,omitempty"`
	ResponseCode *int       `json:"response_code,omitempty"`
	InvoiceUID   *string    `json:"invoice_uid,omitempty"`
	RetryPolicy  *string    `json:"retry_policy,omitempty"`
	StartedAt    *time.Time `json:"started_at,omitempty"`
	EndedAt      *time.Time `json:"ended_at,omitempty"`
}

// List lists the account's webhook deliveries (GET /v1/api/webhooks,
// operation listWebhooks).
func (s *WebhooksService) List(ctx context.Context, p PageParams) ([]Webhook, error) {
	var out struct {
		Webhooks []Webhook `json:"webhooks"`
	}
	if _, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/v1/api/webhooks", Auth: AuthJWT, Query: p.query()}, &out); err != nil {
		return nil, err
	}
	return out.Webhooks, nil
}

// WebhookAttempt is the answer to Webhooks.Attempt.
type WebhookAttempt struct {
	Attempt json.RawMessage `json:"attempt"`
	Webhook Webhook         `json:"webhook"`
}

// Attempt sends the invoice's webhook again now (POST
// /v1/api/webhooks/{uid}/attempts, operation attemptWebhook). Another
// account's invoice gives a 401, not a 403.
func (s *WebhooksService) Attempt(ctx context.Context, invoiceUID string) (*WebhookAttempt, error) {
	var out WebhookAttempt
	if _, err := s.c.call(ctx, Request{Method: http.MethodPost, Path: "/v1/api/webhooks/" + pathEscape(invoiceUID) + "/attempts", Auth: AuthJWT}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// EventsService wraps the stored server events. Get it from Client.Events.
// These are rows of the server's events table with legacy topic names, not
// CloudEvents; see the events subpackage for the CloudEvents contract.
type EventsService struct{ c *Client }

// StoredEvent is a row of the server's events table.
type StoredEvent struct {
	ID         int64   `json:"id"`
	AccountID  *int64  `json:"account_id,omitempty"`
	AppID      *int64  `json:"app_id,omitempty"`
	InvoiceUID *string `json:"invoice_uid,omitempty"`
	// Type is the server's wire topic, for example invoice.paid.
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	Namespace string          `json:"namespace,omitempty"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
	// Raw is the row exactly as the server sent it.
	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON keeps the raw row in Raw.
func (e *StoredEvent) UnmarshalJSON(b []byte) error {
	type plain StoredEvent
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*e = StoredEvent(p)
	e.Raw = append(json.RawMessage(nil), b...)
	return nil
}

// ListForAccount lists the account's stored events (GET
// /v1/api/account/events, operation listAccountEvents, JWT).
func (s *EventsService) ListForAccount(ctx context.Context) ([]StoredEvent, error) {
	var out struct {
		Events []StoredEvent `json:"events"`
	}
	if _, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/v1/api/account/events", Auth: AuthJWT}, &out); err != nil {
		return nil, err
	}
	return out.Events, nil
}

// ListForInvoice lists an invoice's stored events (GET
// /v1/api/invoices/{uid}/events, operation listInvoiceEvents, JWT). order is
// "asc", "desc" or empty for the server default.
func (s *EventsService) ListForInvoice(ctx context.Context, invoiceUID, order string) ([]StoredEvent, error) {
	q := url.Values{}
	if order != "" {
		q.Set("order", order)
	}
	var out struct {
		Events []StoredEvent `json:"events"`
	}
	if _, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/v1/api/invoices/" + pathEscape(invoiceUID) + "/events", Auth: AuthJWT, Query: q}, &out); err != nil {
		return nil, err
	}
	return out.Events, nil
}
