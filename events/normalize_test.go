package events_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anypay/anypay-go/events"
)

// Runs every legacy normalizer vector from anypay-spec vectors/normalizer.
// For event, canonical and raw results the whole result must equal expected;
// for errors, kind and code.
func TestNormalizerVectors(t *testing.T) {
	files, _ := filepath.Glob("../testdata/spec/vectors/normalizer/[0-9][0-9][0-9]-*.json")
	if len(files) < 20 {
		t.Fatalf("expected at least 20 normalizer vectors, found %d", len(files))
	}
	produced := map[string]bool{}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var v struct {
				Input    json.RawMessage `json:"input"`
				Expected json.RawMessage `json:"expected"`
			}
			if err := json.Unmarshal(b, &v); err != nil {
				t.Fatal(err)
			}
			input := append([]byte(nil), v.Input...)
			got := events.NormalizeLegacy(input)
			if !bytes.Equal(input, v.Input) {
				t.Fatal("NormalizeLegacy changed its input")
			}

			var want map[string]any
			_ = json.Unmarshal(v.Expected, &want)
			if want["kind"] == "error" {
				if string(got.Kind) != "error" || got.Code != want["code"] {
					t.Fatalf("got %s/%s (%s), want error/%v", got.Kind, got.Code, got.Message, want["code"])
				}
				return
			}
			gotJSON, _ := json.Marshal(got)
			if !jsonEqual(gotJSON, v.Expected) {
				t.Fatalf("\n got %s\nwant %s", gotJSON, v.Expected)
			}
			if got.Kind == events.LegacyEvent {
				produced[got.Type] = true
				ev, err := got.ToEvent("id-1", time.Now())
				if err != nil {
					t.Fatalf("ToEvent: %v", err)
				}
				if _, err := ev.DecodeData(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	for _, r := range events.Types() {
		if r.LegacyTopic != "" && !produced[r.Type] {
			t.Errorf("no vector produces %s (legacy topic %s)", r.Type, r.LegacyTopic)
		}
	}
}

func TestNormalizerEdgeCases(t *testing.T) {
	cases := map[string]string{
		"not json":        "unrecognized-shape",
		`{"a":1} {"b":2}`: "unrecognized-shape",
		`{"topic":"invoice.created","payload":{"invoice":{"uid":"u","status":"unpaid","quote":{"value":1e21,"currency":"USD"}}}}`:             "",
		`{"topic":"invoice.created","payload":{"invoice":{"uid":"u","status":"unpaid","quote":{"value":"1e5","currency":"USD"}}}}`:            "bad-decimal",
		`{"topic":"invoice.created","payload":{"invoice":{"uid":"u","status":"unpaid","quote":{"value":true,"currency":"USD"}}}}`:             "bad-decimal",
		`{"topic":"invoice.created","payload":{"invoice":{"uid":"u","status":"unpaid","quote":{"value":10,"amount":10.0,"currency":"USD"}}}}`: "",
		`{"topic":"invoice.created","payload":{"invoice":{"uid":"u","status":"unpaid","quote":{"value":10,"amount":"10","currency":"USD"}}}}`: "conflicting-fields",
	}
	for in, code := range cases {
		got := events.NormalizeLegacy([]byte(in))
		if code == "" {
			if got.Kind != events.LegacyEvent {
				t.Errorf("%s: got %+v", in, got)
			}
			continue
		}
		if got.Kind != events.LegacyError || got.Code != code {
			t.Errorf("%s: got %s/%s, want %s", in, got.Kind, got.Code, code)
		}
	}
	got := events.NormalizeLegacy([]byte(`{"topic":"invoice.created","payload":{"invoice":{"uid":"u","status":"unpaid","quote":{"value":1e21,"currency":"USD"}}}}`))
	if !bytes.Contains(got.Data, []byte(`"amount":"1000000000000000000000"`)) {
		t.Errorf("1e21 not expanded: %s", got.Data)
	}
	if _, err := (events.LegacyResult{Kind: events.LegacyRaw}).ToEvent("x", time.Now()); err == nil {
		t.Error("ToEvent accepted a raw result")
	}
}
