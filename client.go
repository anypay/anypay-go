// Package anypay is the Go client for the Anypay REST API.
//
// It is built from the contracts in https://github.com/anypay/anypay-spec: the
// OpenAPI 3.1 document (openapi/anypay.yaml), the CloudEvents schemas (see the
// events subpackage) and the language-neutral test vectors, which this
// package's tests run. SPEC.lock names the spec snapshot in use.
//
// A Client holds the base URL, the HTTP client and any credentials. Every
// operation uses the auth scheme the spec names for it and fails with
// ErrNoCredentials before sending anything when that credential is missing.
// Credentials can be set once with options, or per call on a cheap copy:
//
//	c := anypay.New(anypay.WithAccessToken(os.Getenv("ANYPAY_ACCESS_TOKEN")))
//	inv, err := c.Invoices.Create(ctx, anypay.CreateInvoiceParams{
//		Amount:   anypay.MustDecimal("10.50"),
//		Currency: "USD",
//	})
//
//	jwtClient := c.With(anypay.WithJWT(token))
package anypay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

// Version is this library's version, sent in the default User-Agent.
const Version = "0.1.0-dev"

// DefaultBaseURL is the production API.
const DefaultBaseURL = "https://api.anypayx.com"

// maxResponseBytes caps how much of a response body is read (10 MiB).
const maxResponseBytes = 10 << 20

// Client talks to the Anypay REST API. It is safe for concurrent use. Create
// one with New; the zero value is not usable.
type Client struct {
	baseURL    string
	httpClient *http.Client
	userAgent  string
	creds      credentials
	hooks      []func(*http.Request)

	// Invoices: create, read, list and cancel invoices.
	Invoices *InvoicesService
	// PaymentRequests: app-scoped payment requests (POST /r).
	PaymentRequests *PaymentRequestsService
	// Prices: prices, conversions and coins.
	Prices *PricesService
	// Account: access tokens, login and the authenticated account.
	Account *AccountService
	// Addresses: receiving addresses of the authenticated account.
	Addresses *AddressesService
	// Webhooks: webhook delivery records and manual attempts.
	Webhooks *WebhooksService
	// Events: stored server events for an account or an invoice.
	Events *EventsService
}

// Option configures a Client.
type Option func(*Client)

// New returns a Client for DefaultBaseURL with a 30 second timeout, configured
// by opts.
func New(opts ...Option) *Client {
	c := &Client{
		baseURL:    DefaultBaseURL,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		userAgent:  fmt.Sprintf("anypay-go/%s (%s; %s; %s)", Version, runtime.GOOS, runtime.GOARCH, runtime.Version()),
	}
	for _, o := range opts {
		o(c)
	}
	c.bind()
	return c
}

// With returns a copy of c with opts applied, for example to use a different
// credential for one call. c is not changed.
func (c *Client) With(opts ...Option) *Client {
	cp := *c
	cp.hooks = append([]func(*http.Request){}, c.hooks...)
	for _, o := range opts {
		o(&cp)
	}
	cp.bind()
	return &cp
}

func (c *Client) bind() {
	c.Invoices = &InvoicesService{c}
	c.PaymentRequests = &PaymentRequestsService{c}
	c.Prices = &PricesService{c}
	c.Account = &AccountService{c}
	c.Addresses = &AddressesService{c}
	c.Webhooks = &WebhooksService{c}
	c.Events = &EventsService{c}
}

// BaseURL returns the API base URL in use, without a trailing slash.
func (c *Client) BaseURL() string { return c.baseURL }

// WithBaseURL sets the API base URL, for example a staging server or an
// httptest server. A trailing slash is removed.
func WithBaseURL(u string) Option {
	return func(c *Client) { c.baseURL = strings.TrimRight(u, "/") }
}

// WithHTTPClient sets the *http.Client used for requests. nil keeps the default.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) {
		if h != nil {
			c.httpClient = h
		}
	}
}

// WithUserAgent sets the User-Agent header.
func WithUserAgent(ua string) Option {
	return func(c *Client) { c.userAgent = ua }
}

// WithRequestHook adds a function called with every outgoing request just
// before it is sent, after auth headers are set. Use it for logging or extra
// headers. Do not log the Authorization header: it carries secrets.
func WithRequestHook(f func(*http.Request)) Option {
	return func(c *Client) {
		if f != nil {
			c.hooks = append(c.hooks, f)
		}
	}
}

// Request describes one raw API call for Client.Do.
type Request struct {
	Method string
	// Path is the API path, for example "/invoices". It may carry a query string.
	Path string
	// Auth is the scheme to authenticate with. AuthNone sends no credentials.
	Auth AuthScheme
	// Body is JSON-encoded when it is not nil. A json.RawMessage or []byte is
	// sent as is.
	Body any
	// Query is appended to Path.
	Query url.Values
	// Header adds or replaces request headers (not Authorization).
	Header http.Header
}

// Response is a raw API response. Body holds the whole body.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// Do sends a raw request with the client's base URL, User-Agent and the
// credential for req.Auth, and returns the response. Any non-2xx status is
// returned as an *APIError (with the response still filled in). Use it for
// routes this package does not wrap, or to send an exact body.
func (c *Client) Do(ctx context.Context, req Request) (*Response, error) {
	var body io.Reader
	switch b := req.Body.(type) {
	case nil:
	case json.RawMessage:
		body = bytes.NewReader(b)
	case []byte:
		body = bytes.NewReader(b)
	default:
		buf, err := json.Marshal(b)
		if err != nil {
			return nil, fmt.Errorf("anypay: encode request body: %w", err)
		}
		body = bytes.NewReader(buf)
	}

	u := c.baseURL + req.Path
	if len(req.Query) > 0 {
		sep := "?"
		if strings.Contains(req.Path, "?") {
			sep = "&"
		}
		u += sep + req.Query.Encode()
	}
	hreq, err := http.NewRequestWithContext(ctx, req.Method, u, body)
	if err != nil {
		return nil, fmt.Errorf("anypay: build request: %w", err)
	}
	hreq.Header.Set("Accept", "application/json")
	if body != nil {
		hreq.Header.Set("Content-Type", "application/json")
	}
	if c.userAgent != "" {
		hreq.Header.Set("User-Agent", c.userAgent)
	}
	for k, v := range req.Header {
		if http.CanonicalHeaderKey(k) == "Authorization" {
			continue
		}
		hreq.Header[http.CanonicalHeaderKey(k)] = v
	}
	if err := c.creds.apply(hreq, req.Auth); err != nil {
		return nil, err
	}
	for _, h := range c.hooks {
		h(hreq)
	}

	hresp, err := c.httpClient.Do(hreq)
	if err != nil {
		return nil, fmt.Errorf("anypay: %s %s: %w", req.Method, req.Path, err)
	}
	defer func() { _ = hresp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(hresp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("anypay: read response of %s %s: %w", req.Method, req.Path, err)
	}
	resp := &Response{StatusCode: hresp.StatusCode, Header: hresp.Header, Body: data}
	if hresp.StatusCode < 200 || hresp.StatusCode > 299 {
		return resp, newAPIError(req.Method, req.Path, resp)
	}
	return resp, nil
}

// call sends req and decodes a 2xx JSON body into out (when out is not nil).
func (c *Client) call(ctx context.Context, req Request, out any) (*Response, error) {
	resp, err := c.Do(ctx, req)
	if err != nil {
		return resp, err
	}
	if out != nil {
		if err := decodeJSON(resp.Body, out); err != nil {
			return resp, fmt.Errorf("anypay: decode response of %s %s: %w", req.Method, req.Path, err)
		}
	}
	return resp, nil
}

func decodeJSON(data []byte, out any) error {
	if raw, ok := out.(*json.RawMessage); ok {
		if !json.Valid(data) {
			return fmt.Errorf("invalid JSON")
		}
		*raw = append((*raw)[:0], data...)
		return nil
	}
	return json.Unmarshal(data, out)
}

// pathEscape escapes one path segment.
func pathEscape(s string) string { return url.PathEscape(s) }
