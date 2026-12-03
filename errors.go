package anypay

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// Sentinel errors. An *APIError unwraps to one of these when it applies, so
// errors.Is(err, anypay.ErrNotFound) works on any operation's error.
var (
	// ErrNoCredentials: the operation needs a credential the client does not
	// have. Nothing was sent.
	ErrNoCredentials = errors.New("anypay: missing credentials")
	// ErrUnauthorized: the server answered 401.
	ErrUnauthorized = errors.New("anypay: unauthorized")
	// ErrNotFound: the server answered 404, or (for Invoices.Get) the 500 it
	// sends for an unknown uid.
	ErrNotFound = errors.New("anypay: not found")
	// ErrBadRequest: the server answered 400.
	ErrBadRequest = errors.New("anypay: bad request")
	// ErrAlreadyCancelled: Invoices.Cancel found the invoice already cancelled.
	ErrAlreadyCancelled = errors.New("anypay: invoice already cancelled")
	// ErrServer: the server answered 5xx.
	ErrServer = errors.New("anypay: server error")
)

// NoCredentialsError says which credential is missing. It matches
// ErrNoCredentials with errors.Is.
type NoCredentialsError struct {
	Scheme AuthScheme
}

func (e *NoCredentialsError) Error() string {
	switch e.Scheme {
	case AuthAccessToken:
		return "anypay: missing credentials: this operation needs an access token (WithAccessToken)"
	case AuthAppToken:
		return "anypay: missing credentials: this operation needs an app token (WithAppToken)"
	case AuthEmailPassword:
		return "anypay: missing credentials: this operation needs an email and password (WithEmailPassword)"
	case AuthJWT:
		return "anypay: missing credentials: this operation needs a JWT from Account.Login (WithJWT)"
	}
	return "anypay: missing credentials"
}

// Is reports whether target is ErrNoCredentials.
func (e *NoCredentialsError) Is(target error) bool { return target == ErrNoCredentials }

// APIError is a non-2xx answer from the server. Use errors.As to read it.
type APIError struct {
	// StatusCode is the HTTP status.
	StatusCode int
	// Method and Path name the request.
	Method, Path string
	// Message is the server's message: the Boom `message`, or the `error` of a
	// {"error": "..."} body, or the status text when the body has neither.
	Message string
	// ErrorName is the Boom `error` field (for example "Not Found"), if any.
	ErrorName string
	// Body is the raw response body.
	Body []byte

	kind error
}

func newAPIError(method, path string, r *Response) *APIError {
	e := &APIError{StatusCode: r.StatusCode, Method: method, Path: path, Body: r.Body}
	var body struct {
		StatusCode int    `json:"statusCode"`
		Error      string `json:"error"`
		Message    string `json:"message"`
	}
	if json.Unmarshal(r.Body, &body) == nil {
		switch {
		case body.Message != "":
			e.Message, e.ErrorName = body.Message, body.Error
		case body.Error != "":
			e.Message = body.Error
		}
	}
	if e.Message == "" {
		e.Message = http.StatusText(r.StatusCode)
	}
	switch {
	case r.StatusCode == http.StatusUnauthorized:
		e.kind = ErrUnauthorized
	case r.StatusCode == http.StatusNotFound:
		e.kind = ErrNotFound
	case r.StatusCode == http.StatusBadRequest:
		e.kind = ErrBadRequest
	case r.StatusCode >= 500:
		e.kind = ErrServer
	}
	return e
}

func (e *APIError) Error() string {
	return fmt.Sprintf("anypay: %s %s: %d %s", e.Method, e.Path, e.StatusCode, e.Message)
}

// Unwrap returns the sentinel error for the status (ErrNotFound and so on),
// or nil.
func (e *APIError) Unwrap() error { return e.kind }
