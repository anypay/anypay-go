package anypay

import (
	"encoding/base64"
	"fmt"
	"net/http"
)

// AuthScheme names one of the security schemes in the OpenAPI document.
type AuthScheme string

const (
	// AuthNone sends no credentials (public routes).
	AuthNone AuthScheme = ""
	// AuthAccessToken is an account access token: Basic base64("<uid>:").
	AuthAccessToken AuthScheme = "accessToken"
	// AuthAppToken is an app access token, same encoding as AuthAccessToken.
	AuthAppToken AuthScheme = "appToken"
	// AuthEmailPassword is Basic base64("<email>:<password>"), only for
	// POST /access_tokens.
	AuthEmailPassword AuthScheme = "emailPassword"
	// AuthJWT is Bearer <jwt>, the JWT from POST /v1/api/account/login.
	AuthJWT AuthScheme = "bearerJwt"
)

type credentials struct {
	accessToken string
	appToken    string
	email       string
	password    string
	jwt         string
}

// WithAccessToken sets the account access token (the uid returned by
// POST /access_tokens).
func WithAccessToken(uid string) Option { return func(c *Client) { c.creds.accessToken = uid } }

// WithAppToken sets the app access token used by payment requests.
func WithAppToken(uid string) Option { return func(c *Client) { c.creds.appToken = uid } }

// WithEmailPassword sets the account email and password, used only to get an
// access token (Account.CreateAccessToken). Login takes them as arguments.
func WithEmailPassword(email, password string) Option {
	return func(c *Client) { c.creds.email, c.creds.password = email, password }
}

// WithJWT sets the JWT returned by Account.Login.
func WithJWT(jwt string) Option { return func(c *Client) { c.creds.jwt = jwt } }

// AuthorizationHeader returns the Authorization header value for scheme with
// the given username and password. For AuthJWT, username is the token and
// password is ignored. It is what the client sends, exposed for the auth test
// vectors and for callers that build requests themselves.
func AuthorizationHeader(scheme AuthScheme, username, password string) (string, error) {
	switch scheme {
	case AuthAccessToken, AuthAppToken:
		return basic(username, ""), nil
	case AuthEmailPassword:
		return basic(username, password), nil
	case AuthJWT:
		return "Bearer " + username, nil
	default:
		return "", fmt.Errorf("anypay: unknown auth scheme %q", scheme)
	}
}

func basic(user, pass string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
}

func (cr credentials) apply(r *http.Request, scheme AuthScheme) error {
	var user, pass string
	switch scheme {
	case AuthNone:
		return nil
	case AuthAccessToken:
		user = cr.accessToken
	case AuthAppToken:
		user = cr.appToken
	case AuthEmailPassword:
		user, pass = cr.email, cr.password
	case AuthJWT:
		user = cr.jwt
	}
	if user == "" {
		return &NoCredentialsError{Scheme: scheme}
	}
	v, err := AuthorizationHeader(scheme, user, pass)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", v)
	return nil
}
