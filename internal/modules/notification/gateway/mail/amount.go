package mail

import (
	"fmt"

	"golang.org/x/text/currency"
)

// amount writes an amount in the minor unit of the currency code, such as "USD 22.50" for 2250 and "JPY 2250" for the
// same in a currency without one. A code that is no currency gets two decimals.
func amount(minor int64, code string) string {
	decimals := 2
	if unit, err := currency.ParseISO(code); err == nil {
		decimals, _ = currency.Standard.Rounding(unit)
	}
	digits := fmt.Sprintf("%0*d", decimals+1, minor)
	if decimals == 0 {
		return code + " " + digits
	}
	point := len(digits) - decimals
	return code + " " + digits[:point] + "." + digits[point:]
}
