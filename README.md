<p align="center">
  <img src="docs/assets/banner.svg" alt="Anypay Go client" width="100%" />
</p>

# anypay-go

The Go client for the [Anypay](https://www.anypayx.com) REST API and its CloudEvents, built from
[anypay-spec](https://github.com/anypay/anypay-spec): the OpenAPI 3.1 document, the event JSON Schemas and the
language-neutral test vectors. [`SPEC.lock`](SPEC.lock) names the spec snapshot this code is built and tested against.

> **Status: pre-release (v0).** The API may change before v1. The spec it follows is still a draft: some PRs are
> unmerged and the event schemas are `draft` until the open decisions are settled.
>
> Version 0.0.x of this repository was an unrelated server scaffold. It was replaced by this client.

```sh
go get github.com/anypay/anypay-go
```

Requires Go 1.22 or newer.

## Use it

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	anypay "github.com/anypay/anypay-go"
)

func main() {
	ctx := context.Background()
	c := anypay.New(anypay.WithAccessToken(os.Getenv("ANYPAY_ACCESS_TOKEN")))

	inv, err := c.Invoices.Create(ctx, anypay.CreateInvoiceParams{
		Amount:     anypay.MustDecimal("10.50"),
		Currency:   "USD",
		ExternalID: "order-1042",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(inv.UID, c.PaymentURI(inv.UID))

	// Public: anyone with the uid can read an invoice.
	got, err := c.Invoices.Get(ctx, inv.UID)
	switch {
	case errors.Is(err, anypay.ErrNotFound):
		fmt.Println("no such invoice")
	case err != nil:
		log.Fatal(err)
	default:
		fmt.Println(got.Status)
	}
}
```

### Credentials

Each operation uses the auth scheme the spec names for it. If the client does not have that credential, the call
fails with `ErrNoCredentials` and nothing is sent.

| Option | Scheme | Used by |
| --- | --- | --- |
| `WithAccessToken(uid)` | `Basic base64("<uid>:")` | invoices (create, list, cancel, notes) |
| `WithAppToken(uid)` | `Basic base64("<uid>:")` | payment requests (`POST /r`) |
| `WithEmailPassword(email, pw)` | `Basic base64("<email>:<pw>")` | `Account.CreateAccessToken` only |
| `WithJWT(jwt)` | `Bearer <jwt>` | account, addresses, webhooks, stored events |

`c.With(opts...)` returns a copy with other options, so one client can serve several credentials:

```go
login, err := c.Account.Login(ctx, email, password)
me, err := c.With(anypay.WithJWT(login.AccessToken)).Account.Me(ctx)
```

Other options: `WithBaseURL`, `WithHTTPClient`, `WithUserAgent`, `WithRequestHook`.

### Money

Amounts are `anypay.Decimal`, never a float. Requests send them as decimal strings (`"10.50"`), and responses, which
send JSON numbers, are read exactly. Build one with `ParseDecimal("10.50")` or `MustDecimal`.

### Errors

A non-2xx answer is an `*anypay.APIError` with `StatusCode`, `Message` (from the Boom `message` or the `{"error": ...}`
body) and the raw `Body`. It also matches `ErrUnauthorized`, `ErrNotFound`, `ErrBadRequest` or `ErrServer` with
`errors.Is`. Two server quirks from the spec are handled:

- `Invoices.Get` on an unknown uid gets a 500 from the server; it matches `ErrNotFound`.
- `Invoices.Cancel` on a cancelled invoice gets a 500; the client re-reads the invoice and the error matches
  `ErrAlreadyCancelled`.

### Raw responses

Invoices, accounts, invoice lists, payment requests and stored events keep the object exactly as the server sent it
in `Raw`, because the server sends more fields than the contract lists. Responses whose shape the spec has not
settled yet (payments, conversions, notes) are returned as `json.RawMessage`. `Client.Do` sends any request, with an
exact body if needed, and applies the base URL, User-Agent, credentials and error handling.

### Webhooks

Anypay webhooks are not signed. Before acting on one, re-read the invoice with `Invoices.Get` and trust that status.

## Events

[`events`](events) holds the CloudEvents contract: the envelope, the registry of event types
(`com.anypayx.<resource>.<action>.v<N>`) and a generated struct for each type's data. Data is validated against the
spec's JSON Schemas, which are embedded.

```go
ev, err := events.Parse(body)          // checks the envelope
if err == nil {
	err = ev.Validate()                // checks data against the type's schema
}
data, err := ev.DecodeData()
if paid, ok := data.(*events.InvoicePaidV1); ok {
	fmt.Println(paid.Invoice.UID, paid.Payment.TxID)
}
```

### Legacy webhooks

Today the server sends webhooks as a flat invoice row or a `{"topic", "payload"}` message, not as CloudEvents.
`events.NormalizeLegacy` turns any of these into canonical v1 data, following the spec's
[legacy webhook normalizer](https://github.com/anypay/anypay-spec/blob/main/docs/legacy-webhook-normalizer.md)
and passing all of its vectors:

```go
res := events.NormalizeLegacy(body)
switch res.Kind {
case events.LegacyEvent:
	ev, err := res.ToEvent(deliveryID, time.Now()) // full, validated CloudEvent
	_ = ev; _ = err
case events.LegacyCanonical:
	ev, err := events.Parse(res.Event)
	_ = ev; _ = err
case events.LegacyRaw:
	// unknown topic or status: ignore, and do not log res.Raw (it can hold secrets)
case events.LegacyError:
	// res.Code: unrecognized-shape, bad-decimal, conflicting-fields or schema-invalid
}
```

The normalizer does not authenticate anything: webhooks are unsigned, so re-read the invoice before acting.

## What is covered

30 of the 35 operations in the OpenAPI document. The other five are listed in [`openapi_test.go`](openapi_test.go)
with the reason: the JWT copy of invoice creation, a v1 read route the spec says not to use, and three wallet payment
protocol steps. That test fails when the spec gains an operation that is neither wrapped nor skipped.

## Development

```sh
make check   # go generate, golangci-lint, go vet, go test -race, and the generated-code staleness check
```

The tests run every vector in `testdata/spec/vectors` (http, auth, money, uri, events, normalizer). The contract files are
copied from anypay-spec, never edited here:

```sh
scripts/sync-spec.sh ../anypay-spec "main@<commit>"   # copies schemas and vectors, regenerates events/zz_generated.go
```

`internal/specgen` generates the event structs; `events/zz_generated.go` must not be edited by hand.

## License

MIT
