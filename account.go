package anypay

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
)

// AccountService wraps registration, login, access tokens and the
// authenticated account. Get it from Client.Account.
type AccountService struct{ c *Client }

// AccessToken is the answer to Account.CreateAccessToken.
type AccessToken struct {
	// UID is the access token. It is a secret: use it with WithAccessToken.
	UID       string `json:"uid"`
	AccountID int64  `json:"account_id"`
	Email     string `json:"email"`
}

// CreateAccessToken gets an account access token with email and password
// (POST /access_tokens, operation createAccessToken, Basic email:password from
// WithEmailPassword). It sends an empty JSON object as the body.
func (s *AccountService) CreateAccessToken(ctx context.Context) (*AccessToken, error) {
	var out AccessToken
	if _, err := s.c.call(ctx, Request{Method: http.MethodPost, Path: "/access_tokens", Auth: AuthEmailPassword, Body: json.RawMessage("{}")}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Account is the contract part of the account record. The server sends more
// fields (the whole row); they are in Raw and must not be relied on.
type Account struct {
	ID           int64   `json:"id"`
	Email        string  `json:"email,omitempty"`
	Denomination *string `json:"denomination,omitempty"`
	BusinessName *string `json:"business_name,omitempty"`
	// Raw is the user object exactly as the server sent it.
	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON keeps the raw object in Raw.
func (a *Account) UnmarshalJSON(b []byte) error {
	type plain Account
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*a = Account(p)
	a.Raw = append(json.RawMessage(nil), b...)
	return nil
}

// LoginResult is the answer to Account.Login.
type LoginResult struct {
	User Account `json:"user"`
	// AccessToken is a JWT for WithJWT (not an access token uid).
	AccessToken string `json:"accessToken"`
}

// Login logs in with email and password and returns a JWT (POST
// /v1/api/account/login, operation login, no auth). Wrong credentials give a
// 401 matching ErrUnauthorized.
func (s *AccountService) Login(ctx context.Context, email, password string) (*LoginResult, error) {
	var out LoginResult
	body := map[string]string{"email": email, "password": password}
	if _, err := s.c.call(ctx, Request{Method: http.MethodPost, Path: "/v1/api/account/login", Body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Register registers an account (POST /v1/api/account/register, operation
// registerAccount). The response shape is not settled and is returned raw.
func (s *AccountService) Register(ctx context.Context, email, password string) (json.RawMessage, error) {
	var out json.RawMessage
	body := map[string]string{"email": email, "password": password}
	_, err := s.c.call(ctx, Request{Method: http.MethodPost, Path: "/v1/api/account/register", Body: body}, &out)
	return out, err
}

// RequestPasswordReset asks the server to email a password reset link (POST
// /v1/api/account/password-reset, operation requestPasswordReset).
func (s *AccountService) RequestPasswordReset(ctx context.Context, email string) error {
	_, err := s.c.call(ctx, Request{Method: http.MethodPost, Path: "/v1/api/account/password-reset", Body: map[string]string{"email": email}}, nil)
	return err
}

// Me returns the authenticated account (GET /v1/api/account/my-account,
// operation getMyAccount, JWT).
func (s *AccountService) Me(ctx context.Context) (*Account, error) {
	var out struct {
		User Account `json:"user"`
	}
	if _, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/v1/api/account/my-account", Auth: AuthJWT}, &out); err != nil {
		return nil, err
	}
	return &out.User, nil
}

// PageParams pages a list. Zero values are not sent.
type PageParams struct {
	Limit  int
	Offset int
}

func (p PageParams) query() url.Values {
	q := url.Values{}
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	if p.Offset > 0 {
		q.Set("offset", strconv.Itoa(p.Offset))
	}
	return q
}

// Payments lists payments received by the account (GET
// /v1/api/account/payments, operation listPayments, JWT). The shape is not
// settled in the spec, so the whole body is returned raw (the server sends
// {"payments": [...]}).
func (s *AccountService) Payments(ctx context.Context, p PageParams) (json.RawMessage, error) {
	var out json.RawMessage
	_, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/v1/api/account/payments", Auth: AuthJWT, Query: p.query()}, &out)
	return out, err
}
