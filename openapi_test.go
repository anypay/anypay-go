package anypay_test

import (
	"os"
	"sort"
	"testing"

	"gopkg.in/yaml.v3"
)

// Every operation in the OpenAPI document must be either wrapped by this
// library or listed as skipped with a reason. A spec sync that adds an
// operation fails here until someone decides.
var (
	wrappedOperations = map[string]string{
		"createInvoice":            "Invoices.Create",
		"createInvoiceDeprecated":  "Invoices.CreateLegacy",
		"getInvoice":               "Invoices.Get",
		"listInvoices":             "Invoices.List",
		"cancelInvoice":            "Invoices.Cancel",
		"createInvoiceNote":        "Invoices.AddNote",
		"getInvoicePaymentOptions": "Invoices.PaymentOptions",
		"confirmInvoice":           "Invoices.Confirm",
		"getInvoicePayment":        "Invoices.Payment",
		"listInvoiceEvents":        "Events.ListForInvoice",
		"listPaymentOptions":       "Invoices.WalletOptions",
		"createPaymentRequest":     "PaymentRequests.Create",
		"cancelPaymentRequest":     "PaymentRequests.Cancel",
		"listPrices":               "Prices.List",
		"getPriceHistory":          "Prices.History",
		"convertPrice":             "Prices.Convert",
		"listBaseCurrencies":       "Prices.BaseCurrencies",
		"listCoins":                "Prices.Coins",
		"listWebhooks":             "Webhooks.List",
		"attemptWebhook":           "Webhooks.Attempt",
		"registerAccount":          "Account.Register",
		"login":                    "Account.Login",
		"requestPasswordReset":     "Account.RequestPasswordReset",
		"getMyAccount":             "Account.Me",
		"createAccessToken":        "Account.CreateAccessToken",
		"listAccountEvents":        "Events.ListForAccount",
		"listPayments":             "Account.Payments",
		"listAddresses":            "Addresses.List",
		"setAddress":               "Addresses.Set",
		"removeAddress":            "Addresses.Remove",
	}
	skippedOperations = map[string]string{
		"createInvoiceV1":      "JWT variant of createInvoice; same input. Add when a client needs it.",
		"getInvoiceV1":         "Server bug: the handler ignores the path uid. The spec says do not use.",
		"getPaymentRequest":    "Wallet protocol negotiation (BIP70/BIP270/JSON); not a merchant API.",
		"postPaymentProtocolR": "Wallet payment protocol step; not a merchant API.",
		"postPaymentProtocol":  "Wallet payment protocol step; not a merchant API.",
	}
)

func TestOpenAPICoverage(t *testing.T) {
	b, err := os.ReadFile("testdata/spec/openapi/anypay.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string `yaml:"operationId"`
		} `yaml:"paths"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	inSpec := map[string]bool{}
	for _, item := range doc.Paths {
		for _, op := range item {
			if op.OperationID != "" {
				inSpec[op.OperationID] = true
			}
		}
	}
	var missing []string
	for id := range inSpec {
		_, w := wrappedOperations[id]
		_, s := skippedOperations[id]
		if !w && !s {
			missing = append(missing, id)
		}
		if w && s {
			t.Errorf("%s is both wrapped and skipped", id)
		}
	}
	sort.Strings(missing)
	for _, id := range missing {
		t.Errorf("operation %s is neither wrapped nor skipped", id)
	}
	for id := range wrappedOperations {
		if !inSpec[id] {
			t.Errorf("wrapped operation %s is not in the spec", id)
		}
	}
	for id := range skippedOperations {
		if !inSpec[id] {
			t.Errorf("skipped operation %s is not in the spec", id)
		}
	}
}
