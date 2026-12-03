// Package decimal holds the canonical decimal string rules shared by the
// client (anypay.Decimal) and the events package: the pattern from
// common.v1.json#/$defs/Decimal and the exact conversion of JSON numbers.
package decimal

import (
	"math/big"
	"regexp"
	"strings"
)

var (
	pattern    = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)
	jsonNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)
)

// Valid reports whether s is a canonical decimal string.
func Valid(s string) bool { return pattern.MatchString(s) }

// FromJSONNumber converts the text of a JSON number to a canonical decimal
// string exactly. Text that already matches the pattern is kept as is (but
// "-0" becomes "0"); an exponent is expanded and trailing zeros dropped.
func FromJSONNumber(s string) (string, bool) {
	if pattern.MatchString(s) {
		return NormalizeNegZero(s), true
	}
	if !jsonNumber.MatchString(s) {
		return "", false
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return "", false
	}
	return NormalizeNegZero(ratString(r)), true
}

// NormalizeNegZero turns a negative zero ("-0", "-0.00") into its unsigned form.
func NormalizeNegZero(s string) string {
	if strings.HasPrefix(s, "-") && strings.Trim(s[1:], "0.") == "" {
		return s[1:]
	}
	return s
}

// ratString writes r, whose denominator is 2^a * 5^b (r came from decimal
// text), as a plain decimal with no trailing zeros.
func ratString(r *big.Rat) string {
	den := new(big.Int).Set(r.Denom())
	count := func(p int64) int {
		n, m, q := 0, new(big.Int), big.NewInt(p)
		for {
			if m.Mod(den, q); m.Sign() != 0 {
				return n
			}
			den.Div(den, q)
			n++
		}
	}
	places := max(count(2), count(5))
	s := r.FloatString(places)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}
