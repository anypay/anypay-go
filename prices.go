package anypay

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// PricesService wraps the price and coin routes. Get it from Client.Prices.
// All of them are public.
type PricesService struct{ c *Client }

// Price is one stored price.
type Price struct {
	Currency     string     `json:"currency"`
	BaseCurrency string     `json:"base_currency,omitempty"`
	Value        Decimal    `json:"value"`
	UpdatedAt    *time.Time `json:"updatedAt,omitempty"`
	Source       *string    `json:"source,omitempty"`
}

// List returns the current prices (GET /api/v1/prices, operation listPrices).
func (s *PricesService) List(ctx context.Context) ([]Price, error) {
	var out struct {
		Prices []Price `json:"prices"`
	}
	if _, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/api/v1/prices"}, &out); err != nil {
		return nil, err
	}
	return out.Prices, nil
}

// PricePoint is one hourly average.
type PricePoint struct {
	CreatedAt time.Time `json:"createdAt"`
	Avg       Decimal   `json:"avg"`
}

// History returns the hourly average price of currency for the last 30 days,
// oldest first (GET /api/v1/prices/{currency}/history, operation
// getPriceHistory).
func (s *PricesService) History(ctx context.Context, currency string) ([]PricePoint, error) {
	var out []PricePoint
	if _, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/api/v1/prices/" + pathEscape(currency) + "/history"}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Convert converts amount from one currency to another (GET
// /convert/{amount}-{from}/to-{to}, operation convertPrice). The conversion
// object's shape is not settled in the spec and is returned raw.
func (s *PricesService) Convert(ctx context.Context, amount Decimal, from, to string) (json.RawMessage, error) {
	var out struct {
		Conversion json.RawMessage `json:"conversion"`
	}
	path := "/convert/" + pathEscape(amount.String()) + "-" + pathEscape(from) + "/to-" + pathEscape(to)
	if _, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: path}, &out); err != nil {
		return nil, err
	}
	return out.Conversion, nil
}

// BaseCurrencies lists fiat base currencies (GET /base_currencies, operation
// listBaseCurrencies). The shape is not settled in the spec and is returned raw.
func (s *PricesService) BaseCurrencies(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	_, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/base_currencies"}, &out)
	return out, err
}

// Coin is a supported coin with its USD price.
type Coin struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Enabled   bool     `json:"enabled"`
	Logo      *string  `json:"logo,omitempty"`
	Precision *int     `json:"precision,omitempty"`
	Color     *string  `json:"color,omitempty"`
	Price     *Decimal `json:"price,omitempty"`
}

// Coins lists coins (GET /v1/api/system/coins, operation listCoins).
func (s *PricesService) Coins(ctx context.Context) ([]Coin, error) {
	var out struct {
		Coins []Coin `json:"coins"`
	}
	if _, err := s.c.call(ctx, Request{Method: http.MethodGet, Path: "/v1/api/system/coins"}, &out); err != nil {
		return nil, err
	}
	return out.Coins, nil
}
