package anypay

import (
	"context"
	"encoding/json"
	"net/http"
)

// AddressesService wraps the receiving addresses of the authenticated
// account. Get it from Client.Addresses. Every call needs a JWT.
type AddressesService struct{ c *Client }

// AccountAddress is one coin with the account's receiving address.
type AccountAddress struct {
	Currency  string   `json:"currency"`
	Chain     string   `json:"chain,omitempty"`
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Enabled   bool     `json:"enabled"`
	Price     *Decimal `json:"price,omitempty"`
	Icon      string   `json:"icon,omitempty"`
	Address   string   `json:"address"`
	Supported *bool    `json:"supported,omitempty"`
	Wallet    string   `json:"wallet,omitempty"`
	Note      string   `json:"note,omitempty"`
}

// List lists the account's coins and addresses (GET
// /v1/api/account/addresses, operation listAddresses).
func (s *AddressesService) List(ctx context.Context) ([]AccountAddress, error) {
	var out struct {
		Addresses []AccountAddress `json:"addresses"`
	}
	if _, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/v1/api/account/addresses", Auth: AuthJWT}, &out); err != nil {
		return nil, err
	}
	return out.Addresses, nil
}

// SetAddressParams is the body of Addresses.Set.
type SetAddressParams struct {
	Chain    string `json:"chain"`
	Currency string `json:"currency"`
	// Value is the address.
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
}

// SetAddressResult is the stored address.
type SetAddressResult struct {
	Currency string `json:"currency"`
	Value    string `json:"value"`
	Label    string `json:"label,omitempty"`
}

// Set sets the receiving address for a chain and currency (POST
// /v1/api/account/addresses, operation setAddress).
func (s *AddressesService) Set(ctx context.Context, p SetAddressParams) (*SetAddressResult, error) {
	var out struct {
		Address SetAddressResult `json:"address"`
	}
	if _, err := s.c.call(ctx, Request{Method: http.MethodPost, Path: "/v1/api/account/addresses", Auth: AuthJWT, Body: p}, &out); err != nil {
		return nil, err
	}
	return &out.Address, nil
}

// Remove removes the receiving address for a currency code (DELETE
// /v1/api/account/addresses/{code}, operation removeAddress). The body is
// returned raw.
func (s *AddressesService) Remove(ctx context.Context, code string) (json.RawMessage, error) {
	var out json.RawMessage
	_, err := s.c.call(ctx, Request{Method: http.MethodDelete, Path: "/v1/api/account/addresses/" + pathEscape(code), Auth: AuthJWT}, &out)
	return out, err
}
