package events

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/anypay/anypay-go/internal/decimal"
)

// LegacyKind says what NormalizeLegacy produced.
type LegacyKind string

// Result kinds of NormalizeLegacy (anypay-spec docs/legacy-webhook-normalizer.md).
const (
	// LegacyEvent: a legacy message mapped to a registered v1 event.
	LegacyEvent LegacyKind = "event"
	// LegacyCanonical: the input was already a CloudEvent and is returned as is.
	LegacyCanonical LegacyKind = "canonical"
	// LegacyRaw: passed through untouched (unknown topic, untyped payload or
	// unmapped status). Raw may hold secrets and personal data: do not log it.
	LegacyRaw LegacyKind = "raw"
	// LegacyError: a known shape that cannot be normalized; see Code.
	LegacyError LegacyKind = "error"
)

// Error codes of a LegacyError result.
const (
	CodeUnrecognizedShape = "unrecognized-shape"
	CodeBadDecimal        = "bad-decimal"
	CodeConflictingFields = "conflicting-fields"
	CodeSchemaInvalid     = "schema-invalid"
)

// LegacyResult is the result of NormalizeLegacy. Which fields are set depends
// on Kind, as in the spec's Result union.
type LegacyResult struct {
	Kind LegacyKind `json:"kind"`

	// Kind event.
	Type       string          `json:"type,omitempty"`
	Source     string          `json:"source,omitempty"`
	Subject    string          `json:"subject,omitempty"`
	DataSchema string          `json:"dataschema,omitempty"`
	Data       json.RawMessage `json:"data,omitempty"`

	// Kind canonical: the input, unchanged.
	Event json.RawMessage `json:"event,omitempty"`

	// Kind raw: why, the topic if there was one, and the input unchanged.
	Reason string          `json:"reason,omitempty"`
	Topic  string          `json:"topic,omitempty"`
	Raw    json.RawMessage `json:"raw,omitempty"`

	// Kind error. Message is free text.
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// ToEvent turns an event result into a full CloudEvent. Legacy messages have
// no id or time, so the caller supplies them (a unique id and the delivery
// time). It fails for any other kind; for a canonical result use Parse on
// r.Event.
func (r LegacyResult) ToEvent(id string, t time.Time) (*Event, error) {
	if r.Kind != LegacyEvent {
		return nil, fmt.Errorf("events: legacy result of kind %q is not an event", r.Kind)
	}
	ev := &Event{
		SpecVersion:     SpecVersion,
		ID:              id,
		Source:          r.Source,
		Type:            r.Type,
		Time:            t.UTC(),
		Subject:         r.Subject,
		DataContentType: "application/json",
		DataSchema:      r.DataSchema,
		Data:            r.Data,
	}
	if err := ev.Validate(); err != nil {
		return nil, err
	}
	return ev, nil
}

// legacySections lists which parts of the data each legacy topic carries
// (spec "Field mapping"). The event type comes from the registry.
var legacySections = map[string]struct{ quote, payment, confirmation bool }{
	"invoice.created":    {quote: true},
	"invoice.paid":       {payment: true},
	"invoice.cancelled":  {},
	"payment.confirming": {payment: true},
	"payment.confirmed":  {payment: true, confirmation: true},
	"payment.failed":     {payment: true},
}

// flatStatus maps a flat invoice row status to a legacy topic and the
// payment.status it implies. Other statuses pass through raw.
var flatStatus = map[string]struct{ topic, paymentStatus string }{
	"paid":       {"invoice.paid", "paid"},
	"confirming": {"payment.confirming", "confirming"},
	"cancelled":  {"invoice.cancelled", ""},
}

type normalizeError struct{ code, msg string }

func (e *normalizeError) Error() string { return e.msg }

// NormalizeLegacy turns one legacy Anypay webhook body, WebSocket or bus
// message into canonical v1 event data, following anypay-spec
// docs/legacy-webhook-normalizer.md. It accepts a CloudEvent (returned as
// is), a typed {"topic", "payload"} message, or a flat invoice row (the body
// the server POSTs to an invoice's webhook_url). It never calls the server
// and never repairs data: an unknown topic or status passes through raw.
//
// Legacy webhooks are not signed. Before acting on one, re-read the invoice
// from the API (anypay.Client.Invoices.Get) and trust that status.
func NormalizeLegacy(body []byte) LegacyResult {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var input any
	if err := dec.Decode(&input); err != nil || dec.More() {
		return LegacyResult{Kind: LegacyError, Code: CodeUnrecognizedShape, Message: "input is not a single JSON value"}
	}
	res, err := normalizeLegacy(input, body)
	if err != nil {
		var ne *normalizeError
		if !errors.As(err, &ne) {
			ne = &normalizeError{code: CodeSchemaInvalid, msg: err.Error()}
		}
		return LegacyResult{Kind: LegacyError, Code: ne.code, Message: ne.msg}
	}
	return res
}

func normalizeLegacy(input any, body []byte) (LegacyResult, error) {
	in, ok := input.(map[string]any)
	if !ok {
		return LegacyResult{}, &normalizeError{CodeUnrecognizedShape, "input is not a JSON object"}
	}
	raw := json.RawMessage(bytes.TrimSpace(body))

	// 1. Already canonical.
	if has(in, "specversion") {
		return LegacyResult{Kind: LegacyCanonical, Event: raw}, nil
	}

	// 2. Typed {topic, payload}.
	if topic, ok := in["topic"].(string); ok && has(in, "payload") {
		payload := in["payload"]
		// The bus copy nests the envelope once: {topic, payload: {topic, payload}}.
		if p, ok := payload.(map[string]any); ok && p["topic"] == topic && has(p, "payload") {
			payload = p["payload"]
		}
		if !knownTopic(topic) {
			return LegacyResult{Kind: LegacyRaw, Reason: "unknown-topic", Topic: topic, Raw: raw}, nil
		}
		p, ok := payload.(map[string]any)
		if !ok {
			return LegacyResult{Kind: LegacyRaw, Reason: "untyped-payload", Topic: topic, Raw: raw}, nil
		}
		if _, ok := p["invoice"].(map[string]any); !ok {
			return LegacyResult{Kind: LegacyRaw, Reason: "untyped-payload", Topic: topic, Raw: raw}, nil
		}
		return eventFor(topic, p)
	}

	// 3. Flat invoice row.
	uid, uidOK := in["uid"].(string)
	status, statusOK := in["status"].(string)
	if uidOK && statusOK && !has(in, "topic") {
		m, ok := flatStatus[status]
		if !ok || !knownTopic(m.topic) {
			return LegacyResult{Kind: LegacyRaw, Reason: "unmapped-status", Raw: raw}, nil
		}
		payload, err := flatToPayload(in, uid, status, m.paymentStatus)
		if err != nil {
			return LegacyResult{}, err
		}
		return eventFor(m.topic, payload)
	}

	return LegacyResult{}, &normalizeError{CodeUnrecognizedShape, "not a CloudEvent, a {topic, payload} message or a flat invoice row"}
}

func knownTopic(topic string) bool {
	if _, ok := legacySections[topic]; !ok {
		return false
	}
	_, ok := lookupLegacyTopic(topic)
	return ok
}

func lookupLegacyTopic(topic string) (Registration, bool) {
	for _, r := range registered {
		if r.LegacyTopic == topic {
			return r, true
		}
	}
	return Registration{}, false
}

func eventFor(topic string, payload map[string]any) (LegacyResult, error) {
	reg, _ := lookupLegacyTopic(topic)
	data, err := buildData(topic, payload)
	if err != nil {
		return LegacyResult{}, err
	}
	b, err := json.Marshal(data)
	if err != nil {
		return LegacyResult{}, &normalizeError{CodeSchemaInvalid, err.Error()}
	}
	if err := ValidateData(reg.Type, b); err != nil {
		return LegacyResult{}, &normalizeError{CodeSchemaInvalid, fmt.Sprintf("%s: %v", reg.Type, err)}
	}
	subject, _ := data["invoice"].(map[string]any)["uid"].(string)
	return LegacyResult{
		Kind: LegacyEvent, Type: reg.Type, Source: reg.Source, Subject: subject,
		DataSchema: reg.DataSchemaURL(), Data: b,
	}, nil
}

func buildData(topic string, payload map[string]any) (map[string]any, error) {
	sec := legacySections[topic]
	inv, _ := payload["invoice"].(map[string]any)
	invoice := map[string]any{}
	copyKeys(inv, invoice, "uid", "status")
	if q, ok := inv["quote"].(map[string]any); ok && sec.quote {
		quote := map[string]any{}
		amount, err := pick(q, "amount", "value", "invoice.quote.amount")
		if err != nil {
			return nil, err
		}
		if amount != nil {
			d, err := toDecimal(amount, "invoice.quote.amount")
			if err != nil {
				return nil, err
			}
			quote["amount"] = d
		}
		copyKeys(q, quote, "currency")
		invoice["quote"] = quote
	}
	data := map[string]any{"invoice": invoice}
	if p, ok := payload["payment"].(map[string]any); ok && sec.payment {
		payment := map[string]any{}
		copyKeys(p, payment, "chain", "currency")
		txid, err := pick(p, "txid", "hash", "payment.txid")
		if err != nil {
			return nil, err
		}
		if txid != nil {
			payment["txid"] = txid
		}
		copyKeys(p, payment, "status")
		data["payment"] = payment
	}
	if c, ok := payload["confirmation"].(map[string]any); ok && sec.confirmation {
		confirmation := map[string]any{}
		copyKeys(c, confirmation, "hash", "height")
		data["confirmation"] = confirmation
	}
	copyKeys(payload, data, "account_id", "app_id")
	return data, nil
}

func flatToPayload(row map[string]any, uid, status, paymentStatus string) (map[string]any, error) {
	payload := map[string]any{"invoice": map[string]any{"uid": uid, "status": status}}
	if paymentStatus != "" {
		payment := map[string]any{"status": paymentStatus}
		chain := row["currency"]
		if has(row, "chain") {
			chain = row["chain"]
		}
		if chain != nil {
			payment["chain"] = chain
		}
		copyKeys(row, payment, "currency")
		txid, err := pick(row, "txid", "hash", "payment.txid")
		if err != nil {
			return nil, err
		}
		if txid != nil {
			payment["txid"] = txid
		}
		payload["payment"] = payment
	}
	copyKeys(row, payload, "account_id", "app_id")
	return payload, nil
}

// has reports whether key is present and not null.
func has(m map[string]any, key string) bool {
	v, ok := m[key]
	return ok && v != nil
}

func copyKeys(src, dst map[string]any, keys ...string) {
	for _, k := range keys {
		if has(src, k) {
			dst[k] = src[k]
		}
	}
}

// pick returns the canonical field, else the legacy one. Both present and
// different is a conflicting-fields error.
func pick(m map[string]any, canonical, legacy, field string) (any, error) {
	a, b := m[canonical], m[legacy]
	if a != nil && b != nil && !sameJSON(a, b) {
		return nil, &normalizeError{CodeConflictingFields, field + ": " + canonical + " and " + legacy + " are both set and differ"}
	}
	if a != nil {
		return a, nil
	}
	return b, nil
}

// sameJSON is JavaScript strict equality on decoded JSON scalars: same type
// and same value (numbers compared by value).
func sameJSON(a, b any) bool {
	switch x := a.(type) {
	case json.Number:
		y, ok := b.(json.Number)
		if !ok {
			return false
		}
		rx, okx := new(big.Rat).SetString(string(x))
		ry, oky := new(big.Rat).SetString(string(y))
		return okx && oky && rx.Cmp(ry) == 0
	case string, bool:
		return a == b
	}
	return false // objects and arrays are never strictly equal in JS
}

// toDecimal converts a legacy money value to a canonical decimal string.
// Strings must already be decimals; numbers are converted exactly from their
// JSON text, without an exponent.
func toDecimal(v any, field string) (string, error) {
	switch x := v.(type) {
	case string:
		if !decimal.Valid(x) {
			return "", &normalizeError{CodeBadDecimal, fmt.Sprintf("%s: %q is not a decimal string", field, x)}
		}
		return x, nil
	case json.Number:
		if s, ok := decimal.FromJSONNumber(string(x)); ok {
			return s, nil
		}
	}
	return "", &normalizeError{CodeBadDecimal, field + ": expected a number or decimal string"}
}
