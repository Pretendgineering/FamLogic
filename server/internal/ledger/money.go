package ledger

import (
	"errors"
	"math/bits"
	"sort"
)

// MaxMinor is the largest amount, in minor units, that a ledger accepts for one entry or balance. It stays
// well below 2^53 so every amount survives the JSON round trip through a stored record exactly.
const MaxMinor int64 = 1_000_000_000_000_000

// exponent is how many digits a currency has after its decimal point. Amounts are always whole minor units
// (cents, pence, yen); a currency is named by its three-letter code and never converted to another.
var exponent = map[string]int{
	"USD": 2, "EUR": 2, "GBP": 2, "CAD": 2, "AUD": 2, "NZD": 2, "CHF": 2, "SEK": 2, "NOK": 2, "DKK": 2,
	"PLN": 2, "CZK": 2, "HUF": 2, "MXN": 2, "BRL": 2, "ZAR": 2, "INR": 2, "SGD": 2, "HKD": 2, "CNY": 2,
	"ILS": 2, "TRY": 2, "THB": 2, "PHP": 2, "RON": 2, "AED": 2, "SAR": 2, "EGP": 2, "ARS": 2, "COP": 2,
	"JPY": 0, "KRW": 0, "VND": 0, "CLP": 0, "ISK": 0, "UGX": 0,
	"KWD": 3, "BHD": 3, "OMR": 3, "JOD": 3, "TND": 3,
}

// Exponent returns the number of minor-unit digits for a currency code, and whether the code is supported.
func Exponent(code string) (int, bool) {
	e, ok := exponent[code]
	return e, ok
}

// Currencies lists the supported codes, sorted, with their minor-unit digits.
func Currencies() []CurrencyInfo {
	out := make([]CurrencyInfo, 0, len(exponent))
	for c, e := range exponent {
		out = append(out, CurrencyInfo{Code: c, Digits: e})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// CurrencyInfo is one supported currency.
type CurrencyInfo struct {
	Code   string `json:"code"`
	Digits int    `json:"digits"`
}

// ErrAllocate is returned when an amount cannot be shared out as asked.
var ErrAllocate = errors.New("the amount cannot be shared out that way")

// Allocate shares total (minor units, may be negative) across parts in proportion to weights and returns one
// amount for each weight. The amounts always add up to total exactly: each part gets the whole minor units
// its share earns, and the units left over go one each to the parts with the largest remainders, the earlier
// part first on a tie. No weight may be negative and at least one must be above zero.
func Allocate(total int64, weights []int64) ([]int64, error) {
	if len(weights) == 0 {
		return nil, ErrAllocate
	}
	var sum int64
	for _, w := range weights {
		if w < 0 || w > MaxMinor {
			return nil, ErrAllocate
		}
		sum += w
	}
	if sum <= 0 {
		return nil, ErrAllocate
	}
	neg := total < 0
	abs := total
	if neg {
		abs = -total
	}
	type part struct {
		i    int
		rem  int64
		base int64
	}
	parts := make([]part, len(weights))
	var given int64
	for i, w := range weights {
		// abs * w can exceed int64, so split the multiplication in two exact steps.
		base, rem := mulDiv(abs, w, sum)
		parts[i] = part{i: i, rem: rem, base: base}
		given += base
	}
	left := abs - given
	order := make([]part, len(parts))
	copy(order, parts)
	sort.SliceStable(order, func(a, b int) bool { return order[a].rem > order[b].rem })
	for k := int64(0); k < left; k++ {
		parts[order[k].i].base++
	}
	out := make([]int64, len(weights))
	for i, p := range parts {
		out[i] = p.base
		if neg {
			out[i] = -p.base
		}
	}
	return out, nil
}

// mulDiv returns floor(a*b/c) and a*b mod c, exactly, for 0 <= a <= MaxMinor and 0 <= b <= c, c > 0. The
// product is 128 bits wide, so it goes through math/bits.
func mulDiv(a, b, c int64) (q, r int64) {
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	qq, rr := bits.Div64(hi, lo, uint64(c)) // hi < c because a*b/c <= a < 2^64
	return int64(qq), int64(rr)
}
