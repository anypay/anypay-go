package anypay_test

// Conformance tests driven by the anypay-spec test vectors in testdata/spec
// (copied by scripts/sync-spec.sh). Every vector file must be run: a vector
// of an operation this file does not know fails the test, so a spec sync that
// adds vectors cannot pass silently.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	anypay "github.com/anypay/anypay-go"
)

const vectorsDir = "testdata/spec/vectors"

type vector struct {
	Kind        string          `json:"kind"`
	ID          string          `json:"id"`
	Description string          `json:"description"`
	Operation   string          `json:"operation"`
	Request     *httpRequest    `json:"request"`
	Response    *httpResponse   `json:"response"`
	Input       json.RawMessage `json:"input"`
	Expected    json.RawMessage `json:"expected"`
}

type httpRequest struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers"`
	Body    json.RawMessage   `json:"body"`
}

type httpResponse struct {
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body"`
}

func loadVectors(t *testing.T, kind string) []vector {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(vectorsDir, kind, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no %s vectors in %s", kind, vectorsDir)
	}
	out := make([]vector, 0, len(files))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var v vector
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if v.Kind != kind {
			t.Fatalf("%s: kind %q in folder %q", f, v.Kind, kind)
		}
		out = append(out, v)
	}
	return out
}

func TestVectorsAuth(t *testing.T) {
	for _, v := range loadVectors(t, "auth") {
		t.Run(v.ID, func(t *testing.T) {
			var in struct {
				Scheme   string `json:"scheme"`
				Username string `json:"username"`
				Password string `json:"password"`
			}
			var want struct {
				Header string `json:"header"`
				Value  string `json:"value"`
			}
			mustUnmarshal(t, v.Input, &in)
			mustUnmarshal(t, v.Expected, &want)
			if want.Header != "Authorization" {
				t.Fatalf("unexpected header %q", want.Header)
			}
			got, err := anypay.AuthorizationHeader(anypay.AuthScheme(in.Scheme), in.Username, in.Password)
			if err != nil {
				t.Fatal(err)
			}
			if got != want.Value {
				t.Fatalf("got %q, want %q", got, want.Value)
			}
		})
	}
}

func TestVectorsMoney(t *testing.T) {
	for _, v := range loadVectors(t, "money") {
		t.Run(v.ID, func(t *testing.T) {
			var in struct {
				Wire      *json.Number `json:"wire"`
				Canonical *string      `json:"canonical"`
			}
			var want struct {
				Canonical string `json:"canonical"`
				Error     string `json:"error"`
			}
			dec := json.NewDecoder(bytes.NewReader(v.Input))
			dec.UseNumber()
			if err := dec.Decode(&in); err != nil {
				t.Fatal(err)
			}
			mustUnmarshal(t, v.Expected, &want)

			var got anypay.Decimal
			var err error
			switch {
			case in.Wire != nil:
				// Both the exact path and the float path must give the canonical form.
				got, err = anypay.DecimalFromJSONNumber(*in.Wire)
				if err == nil {
					f, _ := in.Wire.Float64()
					viaFloat, ferr := anypay.DecimalFromFloat(f)
					if ferr != nil || viaFloat.String() != want.Canonical {
						t.Fatalf("DecimalFromFloat(%v) = %q, %v; want %q", f, viaFloat, ferr, want.Canonical)
					}
					var viaJSON anypay.Decimal
					if jerr := json.Unmarshal([]byte(*in.Wire), &viaJSON); jerr != nil || viaJSON.String() != want.Canonical {
						t.Fatalf("UnmarshalJSON(%s) = %q, %v; want %q", *in.Wire, viaJSON, jerr, want.Canonical)
					}
				}
			case in.Canonical != nil:
				got, err = anypay.ParseDecimal(*in.Canonical)
			default:
				t.Fatal("vector has neither wire nor canonical input")
			}

			if want.Error != "" {
				if want.Error != "invalid_decimal" {
					t.Fatalf("unknown expected error %q", want.Error)
				}
				if !errors.Is(err, anypay.ErrInvalidDecimal) {
					t.Fatalf("got %q, %v; want ErrInvalidDecimal", got, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.String() != want.Canonical {
				t.Fatalf("got %q, want %q", got, want.Canonical)
			}
			// Requests carry the canonical form as a JSON string (RequestAmount).
			b, _ := json.Marshal(got)
			if string(b) != `"`+want.Canonical+`"` {
				t.Fatalf("MarshalJSON = %s", b)
			}
		})
	}
}

func TestVectorsURI(t *testing.T) {
	for _, v := range loadVectors(t, "uri") {
		t.Run(v.ID, func(t *testing.T) {
			var in struct {
				UID   string `json:"uid"`
				Chain string `json:"chain"`
				Base  string `json:"base"`
			}
			var want struct {
				Canonical string `json:"canonical"`
			}
			mustUnmarshal(t, v.Input, &in)
			mustUnmarshal(t, v.Expected, &want)
			if got := anypay.PaymentURI(in.Base, in.UID); got != want.Canonical {
				t.Fatalf("got %q, want %q", got, want.Canonical)
			}
			if got := anypay.New(anypay.WithBaseURL(in.Base + "/")).PaymentURI(in.UID); got != want.Canonical {
				t.Fatalf("client: got %q, want %q", got, want.Canonical)
			}
		})
	}
}

// httpDrivers call the library for one operation, with arguments taken from
// the vector's request, and return the decoded result.
var httpDrivers = map[string]func(ctx context.Context, c *anypay.Client, v vector) (any, error){
	"createInvoice": func(ctx context.Context, c *anypay.Client, v vector) (any, error) {
		var p anypay.CreateInvoiceParams
		if err := json.Unmarshal(v.Request.Body, &p); err != nil {
			return nil, err
		}
		return c.Invoices.Create(ctx, p)
	},
	"cancelInvoice": func(ctx context.Context, c *anypay.Client, v vector) (any, error) {
		return c.Invoices.Cancel(ctx, strings.TrimPrefix(v.Request.Path, "/invoices/"))
	},
	"createPaymentRequest": func(ctx context.Context, c *anypay.Client, v vector) (any, error) {
		var p anypay.CreatePaymentRequestParams
		if err := json.Unmarshal(v.Request.Body, &p); err != nil {
			return nil, err
		}
		return c.PaymentRequests.Create(ctx, p)
	},
	"cancelPaymentRequest": func(ctx context.Context, c *anypay.Client, v vector) (any, error) {
		return nil, c.PaymentRequests.Cancel(ctx, strings.TrimPrefix(v.Request.Path, "/r/"))
	},
	"confirmInvoice": func(ctx context.Context, c *anypay.Client, v vector) (any, error) {
		uid := strings.TrimSuffix(strings.TrimPrefix(v.Request.Path, "/api/v1/invoices/"), "/confirm")
		return c.Invoices.Confirm(ctx, uid)
	},
	"listInvoices": func(ctx context.Context, c *anypay.Client, v vector) (any, error) {
		return c.Invoices.List(ctx, anypay.ListInvoicesParams{})
	},
}

func TestVectorsHTTP(t *testing.T) {
	for _, v := range loadVectors(t, "http") {
		t.Run(v.ID, func(t *testing.T) {
			drive, ok := httpDrivers[v.Operation]
			if !ok {
				t.Fatalf("no driver for operation %q: add one to httpDrivers", v.Operation)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				checkRequest(t, v.Request, r)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(v.Response.Status)
				_, _ = w.Write(v.Response.Body)
			}))
			defer srv.Close()

			opts := []anypay.Option{anypay.WithBaseURL(srv.URL)}
			if user, ok := basicUser(v.Request.Headers["Authorization"]); ok {
				// The operation decides which scheme is used; give the client both.
				opts = append(opts, anypay.WithAccessToken(user), anypay.WithAppToken(user))
			}
			c := anypay.New(opts...)

			got, err := drive(context.Background(), c, v)
			if v.Response.Status >= 200 && v.Response.Status < 300 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				checkResult(t, v, got)
				return
			}

			// An error vector without credentials: the client refuses to send, so
			// check that, then send the same request raw to check error decoding.
			if _, hasAuth := v.Request.Headers["Authorization"]; !hasAuth && errors.Is(err, anypay.ErrNoCredentials) {
				_, err = c.Do(context.Background(), anypay.Request{Method: v.Request.Method, Path: v.Request.Path})
			}
			var ae *anypay.APIError
			if !errors.As(err, &ae) {
				t.Fatalf("got %v, want *APIError", err)
			}
			if ae.StatusCode != v.Response.Status {
				t.Fatalf("status %d, want %d", ae.StatusCode, v.Response.Status)
			}
			var body struct {
				Message string `json:"message"`
				Error   string `json:"error"`
			}
			_ = json.Unmarshal(v.Response.Body, &body)
			wantMsg := body.Message
			if wantMsg == "" {
				wantMsg = body.Error
			}
			if ae.Message != wantMsg {
				t.Fatalf("message %q, want %q", ae.Message, wantMsg)
			}
			switch v.Response.Status {
			case http.StatusUnauthorized:
				mustIs(t, err, anypay.ErrUnauthorized)
			case http.StatusNotFound:
				mustIs(t, err, anypay.ErrNotFound)
			case http.StatusBadRequest:
				mustIs(t, err, anypay.ErrBadRequest)
			}
		})
	}
}

// checkRequest compares the request the client sent with the vector.
func checkRequest(t *testing.T, want *httpRequest, r *http.Request) {
	t.Helper()
	if r.Method != want.Method {
		t.Errorf("method %s, want %s", r.Method, want.Method)
	}
	if r.URL.RequestURI() != want.Path {
		t.Errorf("path %s, want %s", r.URL.RequestURI(), want.Path)
	}
	for k, val := range want.Headers {
		if got := r.Header.Get(k); got != val {
			t.Errorf("header %s = %q, want %q", k, got, val)
		}
	}
	if _, ok := want.Headers["Authorization"]; !ok && r.Header.Get("Authorization") != "" {
		t.Errorf("sent Authorization, vector has none")
	}
	body, _ := io.ReadAll(r.Body)
	if len(want.Body) == 0 {
		if len(body) != 0 {
			t.Errorf("sent body %s, vector has none", body)
		}
		return
	}
	if !jsonEqual(body, want.Body) {
		t.Errorf("body\n got %s\nwant %s", body, want.Body)
	}
}

// checkResult checks that the typed result carries the vector's key fields.
func checkResult(t *testing.T, v vector, got any) {
	t.Helper()
	var body map[string]any
	_ = json.Unmarshal(v.Response.Body, &body)
	switch r := got.(type) {
	case *anypay.Invoice:
		inv := body["invoice"].(map[string]any)
		if r.UID != inv["uid"] || r.Status != inv["status"] || r.Currency != inv["currency"] {
			t.Errorf("invoice %+v does not match %v", r, inv)
		}
		if len(r.PaymentOptions) != len(inv["payment_options"].([]any)) {
			t.Errorf("payment options: got %d", len(r.PaymentOptions))
		}
		if !jsonEqual(r.Raw, mustMarshal(t, inv)) {
			t.Errorf("Raw is not the invoice object")
		}
	case *anypay.CancelledInvoice:
		if r.UID != body["uid"] || r.Status != body["status"] {
			t.Errorf("got %+v, want %v", r, body)
		}
	case *anypay.PaymentRequest:
		if r.InvoiceUID != body["invoice_uid"] || r.URI != body["uri"] || r.Status != body["status"] {
			t.Errorf("got %+v, want %v", r, body)
		}
		if !jsonEqual(r.Raw, v.Response.Body) {
			t.Errorf("Raw is not the response body")
		}
	case *anypay.ConfirmResult:
		if !r.Success {
			t.Errorf("success false")
		}
	case nil:
	default:
		t.Errorf("no result check for %T", got)
	}
}

func basicUser(h string) (string, bool) {
	enc, ok := strings.CutPrefix(h, "Basic ")
	if !ok {
		return "", false
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", false
	}
	user, _, _ := strings.Cut(string(raw), ":")
	return user, true
}

func jsonEqual(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

func mustUnmarshal(t *testing.T, b []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustIs(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("errors.Is(%v, %v) is false", err, target)
	}
}
