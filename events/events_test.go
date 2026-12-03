package events_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anypay/anypay-go/events"
)

// Every event vector in anypay-spec vectors/events must parse, validate, decode
// into its generated struct, and marshal back to the same data: the round trip
// proves the generated struct carries every field of the vector.
func TestEventVectors(t *testing.T) {
	files, err := filepath.Glob("../testdata/spec/vectors/events/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no event vectors: %v", err)
	}
	seen := map[string]bool{}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			ev, err := events.Parse(b)
			if err != nil {
				t.Fatal(err)
			}
			if err := ev.Validate(); err != nil {
				t.Fatal(err)
			}
			d, err := ev.DecodeData()
			if err != nil {
				t.Fatal(err)
			}
			back, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			if !jsonEqual(back, ev.Data) {
				t.Fatalf("data round trip through %T\n got %s\nwant %s", d, back, ev.Data)
			}
			seen[ev.Type] = true
		})
	}
	for _, r := range events.Types() {
		if !seen[r.Type] {
			t.Errorf("no vector for registered type %s", r.Type)
		}
	}
}

func TestEveryEmbeddedSchemaIsRegistered(t *testing.T) {
	files, _ := filepath.Glob("schemas/com.anypayx.*.json")
	if len(files) != len(events.Types()) {
		t.Fatalf("%d schema files, %d registered types", len(files), len(events.Types()))
	}
	for _, f := range files {
		typ := strings.TrimSuffix(filepath.Base(f), ".json")
		r, ok := events.Lookup(typ)
		if !ok {
			t.Errorf("%s is not registered", typ)
			continue
		}
		if r.DataSchemaURL() != events.SchemaBaseURL+filepath.Base(f) {
			t.Errorf("%s: dataschema %s", typ, r.DataSchemaURL())
		}
	}
}

func TestValidateRejects(t *testing.T) {
	good := `{"specversion":"1.0","id":"x1","source":"/anypay/api","type":"com.anypayx.invoice.cancelled.v1","time":"2026-12-02T21:15:00Z","subject":"F28WujS5X","data":{"invoice":{"uid":"F28WujS5X","status":"cancelled"}}}`
	ev, err := events.Parse([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if err := ev.Validate(); err != nil {
		t.Fatal(err)
	}

	cases := map[string]struct {
		in   string
		want error
	}{
		"old namespace": {strings.Replace(good, "com.anypayx.", "com.anypay.", 1), events.ErrInvalidEnvelope},
		"missing id":    {strings.Replace(good, `"id":"x1",`, "", 1), events.ErrInvalidEnvelope},
		"bad source":    {strings.Replace(good, "/anypay/api", "anypay", 1), events.ErrInvalidEnvelope},
		"specversion":   {strings.Replace(good, `"1.0"`, `"0.3"`, 1), events.ErrInvalidEnvelope},
		"data not object": {
			strings.Replace(good, `"data":{"invoice":{"uid":"F28WujS5X","status":"cancelled"}}`, `"data":[1]`, 1), events.ErrInvalidEnvelope,
		},
		"wrong status": {strings.Replace(good, `"status":"cancelled"`, `"status":"paid"`, 1), events.ErrInvalidData},
		"unknown type": {strings.Replace(good, "invoice.cancelled.v1", "invoice.exploded.v1", 1), events.ErrUnknownType},
		"bad traceparent": {
			strings.Replace(good, `"subject"`, `"traceparent":"00-00000000000000000000000000000000-0000000000000001-01","subject"`, 1), events.ErrInvalidEnvelope,
		},
		"wrong dataschema": {
			strings.Replace(good, `"subject"`, `"dataschema":"https://example.com/x.json","subject"`, 1), events.ErrInvalidEnvelope,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ev, err := events.Parse([]byte(tc.in))
			if err == nil {
				err = ev.Validate()
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestPIIFieldRejected(t *testing.T) {
	// account.created must never carry an email (propertyNames/not in the schema).
	err := events.ValidateData(events.TypeAccountCreatedV1, []byte(`{"account_id":1177,"email":"a@example.com"}`))
	if !errors.Is(err, events.ErrInvalidData) {
		t.Fatalf("got %v", err)
	}
}

func TestNewEvent(t *testing.T) {
	ext := "wc-order-1042"
	data := events.InvoicePaidV1{
		Invoice: events.InvoicePaidV1Invoice{UID: "F28WujS5X", Status: "paid", ExternalID: &ext},
		Payment: events.InvoicePaidV1Payment{Chain: "BSV", Currency: "BSV", TxID: "f3752d04", Status: "confirmed"},
	}
	ev, err := events.NewEvent(events.TypeInvoicePaidV1, "id-1", time.Date(2026, 12, 2, 21, 15, 0, 0, time.UTC), "F28WujS5X", data)
	if err != nil {
		t.Fatal(err)
	}
	if ev.DataSchema != events.SchemaBaseURL+"com.anypayx.invoice.paid.v1.json" || ev.Source != "/anypay/api" {
		t.Fatalf("envelope %+v", ev)
	}
	b, _ := json.Marshal(ev)
	again, err := events.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if err := again.Validate(); err != nil {
		t.Fatal(err)
	}
	d, _ := again.DecodeData()
	if got := d.(*events.InvoicePaidV1); *got.Invoice.ExternalID != ext {
		t.Fatalf("external_id lost: %+v", got)
	}

	data.Payment.TxID = ""
	if _, err := events.NewEvent(events.TypeInvoicePaidV1, "id-2", time.Now(), "F28WujS5X", data); !errors.Is(err, events.ErrInvalidData) {
		t.Fatalf("empty txid: got %v", err)
	}
}

func jsonEqual(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}
