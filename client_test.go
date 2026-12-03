package anypay_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	anypay "github.com/anypay/anypay-go"
)

func server(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestMissingCredentialsSendsNothing(t *testing.T) {
	var hits atomic.Int32
	srv := server(t, func(w http.ResponseWriter, r *http.Request) { hits.Add(1) })
	c := anypay.New(anypay.WithBaseURL(srv.URL))
	ctx := context.Background()

	checks := map[string]error{}
	_, checks["access token"] = c.Invoices.Create(ctx, anypay.CreateInvoiceParams{Amount: anypay.MustDecimal("1")})
	_, checks["app token"] = c.PaymentRequests.Create(ctx, anypay.CreatePaymentRequestParams{})
	_, checks["jwt"] = c.Account.Me(ctx)
	_, checks["email/password"] = c.Account.CreateAccessToken(ctx)
	for name, err := range checks {
		if !errors.Is(err, anypay.ErrNoCredentials) {
			t.Errorf("%s: got %v", name, err)
		}
		var nce *anypay.NoCredentialsError
		if !errors.As(err, &nce) || nce.Scheme == anypay.AuthNone {
			t.Errorf("%s: no scheme in %v", name, err)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("%d requests sent", hits.Load())
	}
}

func TestHeadersHooksAndWith(t *testing.T) {
	var gotUA, gotAuth, gotHook string
	srv := server(t, func(w http.ResponseWriter, r *http.Request) {
		gotUA, gotAuth, gotHook = r.UserAgent(), r.Header.Get("Authorization"), r.Header.Get("X-Trace")
		_, _ = io.WriteString(w, `{"user":{"id":7,"email":"a@example.com","extra":"kept"}}`)
	})
	base := anypay.New(
		anypay.WithBaseURL(srv.URL+"/"),
		anypay.WithUserAgent("anypay-cli/test"),
		anypay.WithRequestHook(func(r *http.Request) { r.Header.Set("X-Trace", "1") }),
	)
	c := base.With(anypay.WithJWT("jwt-1"))
	acct, err := c.Account.Me(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if gotUA != "anypay-cli/test" || gotAuth != "Bearer jwt-1" || gotHook != "1" {
		t.Fatalf("ua=%q auth=%q hook=%q", gotUA, gotAuth, gotHook)
	}
	if acct.ID != 7 || !strings.Contains(string(acct.Raw), `"extra":"kept"`) {
		t.Fatalf("account %+v raw %s", acct, acct.Raw)
	}
	// With must not change the original client.
	if _, err := base.Account.Me(context.Background()); !errors.Is(err, anypay.ErrNoCredentials) {
		t.Fatalf("base client got a JWT: %v", err)
	}
}

func TestDefaultUserAgent(t *testing.T) {
	var ua string
	srv := server(t, func(w http.ResponseWriter, r *http.Request) {
		ua = r.UserAgent()
		_, _ = io.WriteString(w, `{"prices":[]}`)
	})
	if _, err := anypay.New(anypay.WithBaseURL(srv.URL)).Prices.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ua, "anypay-go/"+anypay.Version) {
		t.Fatalf("ua %q", ua)
	}
}

func TestDoSendsExactBody(t *testing.T) {
	var body string
	srv := server(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = io.WriteString(w, `{"invoice":{"uid":"u1"},"uid":"u1"}`)
	})
	c := anypay.New(anypay.WithBaseURL(srv.URL), anypay.WithAccessToken("tok"))
	resp, err := c.Do(context.Background(), anypay.Request{
		Method: http.MethodPost, Path: "/invoices", Auth: anypay.AuthAccessToken,
		Body: json.RawMessage(`{"amount":"100"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if body != `{"amount":"100"}` || resp.StatusCode != 200 || !strings.Contains(string(resp.Body), `"u1"`) {
		t.Fatalf("body %q resp %+v", body, resp)
	}
}

func TestCreateLegacyBodyMatchesCLI(t *testing.T) {
	// The CLI pins this exact body for POST /invoices (anypay-cli PR #45).
	var body string
	srv := server(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = io.WriteString(w, `{"success":true,"uid":"u1","invoice":{"uid":"u1","amount":100,"currency":"USD","status":"unpaid","payment_options":[{"uri":"bitcoin:?r=x","chain":"BTC","currency":"BTC","amount":0.0012}]}}`)
	})
	c := anypay.New(anypay.WithBaseURL(srv.URL), anypay.WithAccessToken("tok"))
	inv, err := c.Invoices.CreateLegacy(context.Background(), anypay.CreateInvoiceParams{Amount: anypay.MustDecimal("100")})
	if err != nil {
		t.Fatal(err)
	}
	if body != `{"amount":"100"}` {
		t.Fatalf("body %s", body)
	}
	if inv.Amount.String() != "100" || inv.PaymentOptions[0].Amount.String() != "0.0012" || inv.PaymentOptions[0].URI == "" {
		t.Fatalf("invoice %+v", inv)
	}
}

func TestGetUnknownInvoiceIsNotFound(t *testing.T) {
	srv := server(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = io.WriteString(w, `{"statusCode":500,"error":"Internal Server Error","message":"An internal server error occurred"}`)
	})
	_, err := anypay.New(anypay.WithBaseURL(srv.URL)).Invoices.Get(context.Background(), "nope")
	if !errors.Is(err, anypay.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestGetNestedInvoice(t *testing.T) {
	srv := server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/invoices/F28WujS5X" || r.Header.Get("Authorization") != "" {
			t.Errorf("path %s auth %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = io.WriteString(w, `{"invoice":{"uid":"F28WujS5X","status":"paid","amount":10.5,"currency":"USD","uri":"pay:?r=x","hash":"abc"},"payment":{"txid":"abc"}}`)
	})
	inv, err := anypay.New(anypay.WithBaseURL(srv.URL), anypay.WithAccessToken("ignored")).Invoices.Get(context.Background(), "F28WujS5X")
	if err != nil {
		t.Fatal(err)
	}
	if inv.Status != "paid" || inv.Hash != "abc" || inv.Amount.String() != "10.5" || string(inv.Payment) != `{"txid":"abc"}` {
		t.Fatalf("%+v", inv)
	}
}

func TestCancelTwiceIsAlreadyCancelled(t *testing.T) {
	srv := server(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(500)
			_, _ = io.WriteString(w, `{"statusCode":500,"error":"Internal Server Error","message":"An internal server error occurred"}`)
		case http.MethodGet:
			_, _ = io.WriteString(w, `{"invoice":{"uid":"u1","status":"cancelled","amount":1,"currency":"USD"}}`)
		}
	})
	_, err := anypay.New(anypay.WithBaseURL(srv.URL), anypay.WithAccessToken("tok")).Invoices.Cancel(context.Background(), "u1")
	if !errors.Is(err, anypay.ErrAlreadyCancelled) {
		t.Fatalf("got %v", err)
	}
	var ae *anypay.APIError
	if !errors.As(err, &ae) || ae.StatusCode != 500 {
		t.Fatalf("not an APIError: %v", err)
	}
}

func TestAPIErrorSimpleBody(t *testing.T) {
	srv := server(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = io.WriteString(w, `{"error":"invalid email or password"}`)
	})
	_, err := anypay.New(anypay.WithBaseURL(srv.URL)).Account.Login(context.Background(), "a@example.com", "x")
	var ae *anypay.APIError
	if !errors.As(err, &ae) || ae.Message != "invalid email or password" || !errors.Is(err, anypay.ErrUnauthorized) {
		t.Fatalf("got %#v", err)
	}
	if !strings.Contains(err.Error(), "401") {
		t.Fatalf("error text %q", err.Error())
	}
}

func TestCreateAccessTokenSendsEmptyObject(t *testing.T) {
	srv := server(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		user, pass, ok := r.BasicAuth()
		if string(b) != "{}" || !ok || user != "a@example.com" || pass != "pw" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("body %q auth %v %q %q", b, ok, user, pass)
		}
		_, _ = io.WriteString(w, `{"uid":"tok","account_id":1,"email":"a@example.com"}`)
	})
	tok, err := anypay.New(anypay.WithBaseURL(srv.URL), anypay.WithEmailPassword("a@example.com", "pw")).Account.CreateAccessToken(context.Background())
	if err != nil || tok.UID != "tok" {
		t.Fatalf("%+v %v", tok, err)
	}
}

func TestStoredEventsKeepRaw(t *testing.T) {
	srv := server(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"account_id":1,"events":[{"id":1,"type":"invoice.paid","payload":{"a":1},"createdAt":"2026-12-02T21:15:00.000Z","updatedAt":"2026-12-02T21:15:00.000Z","extra":true}]}`)
	})
	evs, err := anypay.New(anypay.WithBaseURL(srv.URL), anypay.WithJWT("j")).Events.ListForAccount(context.Background())
	if err != nil || len(evs) != 1 || evs[0].Type != "invoice.paid" || !strings.Contains(string(evs[0].Raw), `"extra":true`) {
		t.Fatalf("%+v %v", evs, err)
	}
}

func TestListInvoicesQuery(t *testing.T) {
	srv := server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "limit=10&offset=20" {
			t.Errorf("query %q", r.URL.RawQuery)
		}
		_, _ = io.WriteString(w, `{"invoices":[{"uid":"u1","status":"paid","amount":"10.50"}]}`)
	})
	list, err := anypay.New(anypay.WithBaseURL(srv.URL), anypay.WithAccessToken("t")).Invoices.List(context.Background(), anypay.ListInvoicesParams{Limit: 10, Offset: 20})
	if err != nil || len(list) != 1 || list[0].Amount.String() != "10.50" {
		t.Fatalf("%+v %v", list, err)
	}
}
