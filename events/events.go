// Package events holds the Anypay CloudEvents contract: the envelope, the
// registered event types and a Go struct for each type's data, generated from
// the JSON Schemas in anypay-spec (events/schemas, embedded in this package).
//
// Parse a webhook or bus message that is already a CloudEvent, check it and
// read its data:
//
//	ev, err := events.Parse(body) // checks the envelope
//	if err != nil { ... }
//	if err := ev.Validate(); err != nil { ... } // checks data against the schema
//	d, err := ev.DecodeData()
//	if err != nil { ... }
//	switch d := d.(type) {
//	case *events.InvoicePaidV1:
//		fmt.Println(d.Invoice.UID, d.Payment.TxID)
//	}
//
// Every schema is draft until the open spec decisions are settled; see the
// registry Status field.
package events

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed schemas/*.json
var schemaFS embed.FS

// SpecVersion is the CloudEvents version of every Anypay event.
const SpecVersion = "1.0"

// Errors returned by Parse, Validate and DecodeData.
var (
	ErrInvalidEnvelope = errors.New("events: invalid envelope")
	ErrUnknownType     = errors.New("events: unknown event type")
	ErrInvalidData     = errors.New("events: data does not match the schema")
)

// Registration is one entry of the spec's events/registry.yaml.
type Registration struct {
	Type          string
	Source        string
	Schema        string
	SchemaVersion int
	Status        string
	// LegacyTopic is the server's wire topic for this type, when the registry
	// names one (used by the legacy webhook normalizer).
	LegacyTopic string

	newData func() any
}

// DataSchemaURL is the dataschema URL of the type: SchemaBaseURL + Schema.
func (r Registration) DataSchemaURL() string { return SchemaBaseURL + r.Schema }

// Types returns every registered event type.
func Types() []Registration { return append([]Registration(nil), registered...) }

// Lookup returns the registration of an event type.
func Lookup(eventType string) (Registration, bool) {
	for _, r := range registered {
		if r.Type == eventType {
			return r, true
		}
	}
	return Registration{}, false
}

// Event is a structured-mode JSON CloudEvent (anypay-spec
// events/envelope.schema.json).
type Event struct {
	SpecVersion     string          `json:"specversion"`
	ID              string          `json:"id"`
	Source          string          `json:"source"`
	Type            string          `json:"type"`
	Time            time.Time       `json:"time"`
	Subject         string          `json:"subject,omitempty"`
	DataContentType string          `json:"datacontenttype,omitempty"`
	DataSchema      string          `json:"dataschema,omitempty"`
	Data            json.RawMessage `json:"data"`
	Traceparent     string          `json:"traceparent,omitempty"`
	Actor           string          `json:"actor,omitempty"`
	Env             string          `json:"env,omitempty"`
}

// NewEvent builds an event of a registered type with data marshalled to JSON,
// the registry's source and dataschema, and datacontenttype
// application/json. It validates the result.
func NewEvent(eventType, id string, t time.Time, subject string, data any) (*Event, error) {
	reg, ok := Lookup(eventType)
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownType, eventType)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("events: encode data: %w", err)
	}
	ev := &Event{
		SpecVersion:     SpecVersion,
		ID:              id,
		Source:          reg.Source,
		Type:            eventType,
		Time:            t.UTC(),
		Subject:         subject,
		DataContentType: "application/json",
		DataSchema:      reg.DataSchemaURL(),
		Data:            raw,
	}
	if err := ev.Validate(); err != nil {
		return nil, err
	}
	return ev, nil
}

// Parse decodes a JSON CloudEvent and checks its envelope. It does not check
// data; call Validate for that.
func Parse(b []byte) (*Event, error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(b, &probe); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidEnvelope, err)
	}
	for _, k := range []string{"specversion", "id", "source", "type", "time", "data"} {
		if _, ok := probe[k]; !ok {
			return nil, fmt.Errorf("%w: missing %q", ErrInvalidEnvelope, k)
		}
	}
	var ev Event
	if err := json.Unmarshal(b, &ev); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidEnvelope, err)
	}
	if err := ev.ValidateEnvelope(); err != nil {
		return nil, err
	}
	return &ev, nil
}

var (
	sourcePattern = regexp.MustCompile(`^/anypay(/[a-z0-9][a-z0-9-]*)+$`)
	typePattern   = regexp.MustCompile(`^com\.anypayx(\.[a-z][a-z0-9]*){2,}\.v[1-9][0-9]*$`)
	traceparentRe = regexp.MustCompile(`^[0-9a-f]{2}-([0-9a-f]{32})-([0-9a-f]{16})-[0-9a-f]{2}$`)
	actorPattern  = regexp.MustCompile(`^(user|agent|system):[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// ValidateEnvelope checks the envelope attributes against envelope.schema.json.
func (e *Event) ValidateEnvelope() error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: %s", ErrInvalidEnvelope, fmt.Sprintf(format, a...))
	}
	switch {
	case e.SpecVersion != SpecVersion:
		return bad("specversion must be %q", SpecVersion)
	case e.ID == "":
		return bad("id is empty")
	case !sourcePattern.MatchString(e.Source):
		return bad("source %q", e.Source)
	case !typePattern.MatchString(e.Type):
		return bad("type %q", e.Type)
	case e.Time.IsZero():
		return bad("time is missing")
	case e.DataContentType != "" && e.DataContentType != "application/json":
		return bad("datacontenttype must be application/json")
	case e.Env != "" && e.Env != "production" && e.Env != "staging" && e.Env != "development" && e.Env != "test":
		return bad("env %q", e.Env)
	case e.Actor != "" && !actorPattern.MatchString(e.Actor):
		return bad("actor %q", e.Actor)
	}
	if e.Traceparent != "" {
		m := traceparentRe.FindStringSubmatch(e.Traceparent)
		if m == nil || strings.Trim(m[1], "0") == "" || strings.Trim(m[2], "0") == "" {
			return bad("traceparent %q", e.Traceparent)
		}
	}
	d := bytes.TrimSpace(e.Data)
	if len(d) == 0 || d[0] != '{' {
		return bad("data must be a JSON object")
	}
	return nil
}

// Validate checks the envelope, that the type is registered, that dataschema
// (when set) is the registered one, and that data matches the type's schema.
func (e *Event) Validate() error {
	if err := e.ValidateEnvelope(); err != nil {
		return err
	}
	reg, ok := Lookup(e.Type)
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownType, e.Type)
	}
	if e.DataSchema != "" && e.DataSchema != reg.DataSchemaURL() {
		return fmt.Errorf("%w: dataschema %q, want %q", ErrInvalidEnvelope, e.DataSchema, reg.DataSchemaURL())
	}
	return ValidateData(e.Type, e.Data)
}

// DecodeData decodes data into the generated struct of the event's type, for
// example *InvoicePaidV1. It does not validate; call Validate first.
func (e *Event) DecodeData() (any, error) {
	reg, ok := Lookup(e.Type)
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownType, e.Type)
	}
	v := reg.newData()
	if err := json.Unmarshal(e.Data, v); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidData, err)
	}
	return v, nil
}

var (
	compileOnce sync.Once
	compiled    map[string]*jsonschema.Schema
	compileErr  error
)

func compileSchemas() {
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	entries, err := schemaFS.ReadDir("schemas")
	if err != nil {
		compileErr = err
		return
	}
	for _, ent := range entries {
		if !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		b, err := schemaFS.ReadFile("schemas/" + ent.Name())
		if err != nil {
			compileErr = err
			return
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
		if err != nil {
			compileErr = fmt.Errorf("events: schema %s: %w", ent.Name(), err)
			return
		}
		if err := c.AddResource(SchemaBaseURL+ent.Name(), doc); err != nil {
			compileErr = fmt.Errorf("events: schema %s: %w", ent.Name(), err)
			return
		}
	}
	compiled = map[string]*jsonschema.Schema{}
	for _, r := range registered {
		s, err := c.Compile(r.DataSchemaURL())
		if err != nil {
			compileErr = fmt.Errorf("events: compile %s: %w", r.Schema, err)
			return
		}
		compiled[r.Type] = s
	}
}

// ValidateData checks data against the JSON Schema of eventType.
func ValidateData(eventType string, data []byte) error {
	compileOnce.Do(compileSchemas)
	if compileErr != nil {
		return compileErr
	}
	s, ok := compiled[eventType]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownType, eventType)
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidData, err)
	}
	if err := s.Validate(inst); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidData, err)
	}
	return nil
}
