package anypay_test

import (
	"encoding/json"
	"errors"
	"math"
	"testing"

	anypay "github.com/anypay/anypay-go"
)

func TestDecimalJSON(t *testing.T) {
	cases := map[string]string{
		`10.50`:                  "10.50",
		`"10.50"`:                "10.50",
		`1e-8`:                   "0.00000001",
		`1.5E+3`:                 "1500",
		`-0`:                     "0",
		`123456789.123456789123`: "123456789.123456789123",
		`2.5e-1`:                 "0.25",
	}
	for in, want := range cases {
		var d anypay.Decimal
		if err := json.Unmarshal([]byte(in), &d); err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if d.String() != want {
			t.Errorf("%s: got %s, want %s", in, d, want)
		}
	}
	for _, bad := range []string{`"1e5"`, `".5"`, `"1,000"`, `true`, `"NaN"`} {
		var d anypay.Decimal
		if err := json.Unmarshal([]byte(bad), &d); err == nil {
			t.Errorf("%s: accepted as %s", bad, d)
		}
	}
	var keep = anypay.MustDecimal("3")
	if err := json.Unmarshal([]byte("null"), &keep); err != nil || keep.String() != "3" {
		t.Errorf("null changed the value: %s %v", keep, err)
	}
}

func TestDecimalHelpers(t *testing.T) {
	var zero anypay.Decimal
	if zero.String() != "0" || !zero.IsZero() || !anypay.MustDecimal("0.000").IsZero() || anypay.MustDecimal("0.01").IsZero() {
		t.Fatal("IsZero")
	}
	if anypay.MustDecimal("10.5").Float64() != 10.5 {
		t.Fatal("Float64")
	}
	if anypay.MustDecimal("0.1").Rat().FloatString(1) != "0.1" {
		t.Fatal("Rat")
	}
	if _, err := anypay.DecimalFromFloat(math.NaN()); !errors.Is(err, anypay.ErrInvalidDecimal) {
		t.Fatal("NaN accepted")
	}
	b, _ := json.Marshal(struct {
		A anypay.Decimal `json:"a"`
	}{anypay.MustDecimal("0.010")})
	if string(b) != `{"a":"0.010"}` {
		t.Fatalf("marshal %s", b)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("MustDecimal did not panic")
		}
	}()
	anypay.MustDecimal("abc")
}
