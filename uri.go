package anypay

import "strings"

// PaymentURI returns the canonical payment URI of an invoice,
// pay:?r=<base>/r/<uid> (spec decision D3), for any chain. base is the API
// base URL, for example DefaultBaseURL; a trailing slash is ignored. The
// server's own invoice.uri may use a coin scheme (bitcoin:, dogecoin:, ...).
func PaymentURI(base, uid string) string {
	return "pay:?r=" + strings.TrimRight(base, "/") + "/r/" + uid
}

// PaymentURI returns the canonical payment URI of an invoice on this
// client's base URL.
func (c *Client) PaymentURI(uid string) string { return PaymentURI(c.baseURL, uid) }
