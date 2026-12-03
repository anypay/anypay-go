package anypay_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	anypay "github.com/anypay/anypay-go"
	"github.com/anypay/anypay-go/events"
)

func Example() {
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

func ExampleClient_With() {
	ctx := context.Background()
	c := anypay.New()
	login, err := c.Account.Login(ctx, "merchant@example.com", os.Getenv("ANYPAY_PASSWORD"))
	if err != nil {
		log.Fatal(err)
	}
	me, err := c.With(anypay.WithJWT(login.AccessToken)).Account.Me(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(me.ID)
}

func ExamplePaymentURI() {
	fmt.Println(anypay.PaymentURI(anypay.DefaultBaseURL, "F28WujS5X"))
	// Output: pay:?r=https://api.anypayx.com/r/F28WujS5X
}

func Example_events() {
	body := []byte(`{"specversion":"1.0","id":"e1","source":"/anypay/api","type":"com.anypayx.invoice.cancelled.v1","time":"2026-12-02T21:15:00Z","subject":"F28WujS5X","data":{"invoice":{"uid":"F28WujS5X","status":"cancelled"}}}`)
	ev, err := events.Parse(body)
	if err == nil {
		err = ev.Validate()
	}
	if err != nil {
		log.Fatal(err)
	}
	data, _ := ev.DecodeData()
	if d, ok := data.(*events.InvoiceCancelledV1); ok {
		fmt.Println(d.Invoice.UID, d.Invoice.Status)
	}
	// Output: F28WujS5X cancelled
}
