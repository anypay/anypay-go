package anypay

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/anypay/anypay-go/internal/decimal"
)

// ErrInvalidDecimal is returned for a string that is not a canonical decimal
// (vector error code invalid_decimal).
var ErrInvalidDecimal = errors.New("anypay: invalid_decimal")

// Decimal is an exact money amount. Money is never a binary float in this
// library (spec decision D3/D-3).
//
// A Decimal marshals to a JSON decimal string ("10.50"), which is how request
// amounts are sent (OpenAPI RequestAmount, D3). It unmarshals from a JSON
// number, the way REST responses send amounts (kept exactly, exponents
// expanded), or from a decimal string.
//
// The zero value is the amount 0.
type Decimal struct {
	s string
}

// ParseDecimal parses a canonical decimal string such as "10.50". It rejects
// exponents, a leading or trailing point, leading zeros, NaN and anything
// else that does not match ^-?(0|[1-9][0-9]*)(\.[0-9]+)?$. Digits are kept as
// given, including trailing zeros.
func ParseDecimal(s string) (Decimal, error) {
	if !decimal.Valid(s) {
		return Decimal{}, fmt.Errorf("%w: %q", ErrInvalidDecimal, s)
	}
	return Decimal{s: decimal.NormalizeNegZero(s)}, nil
}

// MustDecimal is ParseDecimal that panics on error, for constants.
func MustDecimal(s string) Decimal {
	d, err := ParseDecimal(s)
	if err != nil {
		panic(err)
	}
	return d
}

// DecimalFromFloat returns the shortest decimal that reads back as f, without
// an exponent: 1e-8 gives "0.00000001", 100 gives "100". NaN and infinities
// are an error. Prefer ParseDecimal: a float may already have lost digits.
func DecimalFromFloat(f float64) (Decimal, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return Decimal{}, fmt.Errorf("%w: %v", ErrInvalidDecimal, f)
	}
	return Decimal{s: decimal.NormalizeNegZero(strconv.FormatFloat(f, 'f', -1, 64))}, nil
}

// DecimalFromJSONNumber converts the text of a JSON number to a Decimal
// exactly. Text that is already canonical is kept; an exponent is expanded
// ("1e-08" gives "0.00000001").
func DecimalFromJSONNumber(n json.Number) (Decimal, error) {
	v, ok := decimal.FromJSONNumber(string(n))
	if !ok {
		return Decimal{}, fmt.Errorf("%w: %q", ErrInvalidDecimal, string(n))
	}
	return Decimal{s: v}, nil
}

// String returns the canonical decimal string. The zero value gives "0".
func (d Decimal) String() string {
	if d.s == "" {
		return "0"
	}
	return d.s
}

// IsZero reports whether d is numerically zero.
func (d Decimal) IsZero() bool {
	return strings.Trim(strings.TrimPrefix(d.String(), "-"), "0.") == ""
}

// Float64 returns d as a float64. It can lose precision; use it for display
// only.
func (d Decimal) Float64() float64 {
	f, _ := strconv.ParseFloat(d.String(), 64)
	return f
}

// Rat returns d as an exact rational number.
func (d Decimal) Rat() *big.Rat {
	r, _ := new(big.Rat).SetString(d.String())
	return r
}

// MarshalJSON writes d as a JSON string, for example "10.50".
func (d Decimal) MarshalJSON() ([]byte, error) { return []byte(`"` + d.String() + `"`), nil }

// UnmarshalJSON accepts a JSON number or a decimal string. null leaves d unchanged.
func (d *Decimal) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		v, err := ParseDecimal(s)
		if err != nil {
			return err
		}
		*d = v
		return nil
	}
	v, err := DecimalFromJSONNumber(json.Number(b))
	if err != nil {
		return err
	}
	*d = v
	return nil
}

// MarshalText writes the canonical decimal string.
func (d Decimal) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalText parses a canonical decimal string.
func (d *Decimal) UnmarshalText(b []byte) error {
	v, err := ParseDecimal(string(b))
	if err != nil {
		return err
	}
	*d = v
	return nil
}
