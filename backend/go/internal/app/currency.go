package app

import (
	"math"
	"strings"
)

var (
	errInvalidCurrency = validationError{detail: invalidCurrencyDetail}
	errInvalidAmount   = validationError{detail: "Amount is invalid"}
)

type unsupportedCurrencyError string

func (unsupportedCurrencyError) Error() string { return "unsupported recorded currency" }

func recordedFractionDigits(code string) (int, error) {
	digits, ok := currencyFractionDigits(code)
	if !ok {
		return 0, unsupportedCurrencyError(code)
	}
	return digits, nil
}

func validCurrency(code string) bool {
	_, ok := currencyFractionDigits(code)
	return ok
}

// currencyFractionDigits uses ISO 4217 List One (SIX, 2026-09-17), excluding
// codes with no defined minor unit. When updating the list, retain recorded
// currencies and their scales so stored amounts keep their meaning.
func currencyFractionDigits(code string) (int, bool) {
	switch code {
	case "BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG", "RWF",
		"UGX", "UYI", "VND", "VUV", "XAF", "XOF", "XPF":
		return 0, true
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3, true
	case "CLF", "UYW":
		return 4, true
	case "AED", "AFN", "ALL", "AMD", "AOA", "ARS", "AUD", "AWG", "AZN",
		"BAM", "BBD", "BDT", "BMD", "BND", "BOB", "BOV", "BRL", "BSD", "BTN", "BWP", "BYN", "BZD",
		"CAD", "CDF", "CHE", "CHF", "CHW", "CNY", "COP", "COU", "CRC", "CUP", "CVE", "CZK",
		"DKK", "DOP", "DZD", "EGP", "ERN", "ETB", "EUR", "FJD", "FKP",
		"GBP", "GEL", "GHS", "GIP", "GMD", "GTQ", "GYD", "HKD", "HNL", "HTG", "HUF",
		"IDR", "ILS", "INR", "IRR", "JMD", "KES", "KGS", "KHR", "KPW", "KYD", "KZT",
		"LAK", "LBP", "LKR", "LRD", "LSL",
		"MAD", "MDL", "MGA", "MKD", "MMK", "MNT", "MOP", "MRU", "MUR", "MVR", "MWK", "MXN", "MXV", "MYR", "MZN",
		"NAD", "NGN", "NIO", "NOK", "NPR", "NZD", "PAB", "PEN", "PGK", "PHP", "PKR", "PLN",
		"QAR", "RON", "RSD", "RUB",
		"SAR", "SBD", "SCR", "SDG", "SEK", "SGD", "SHP", "SLE", "SOS", "SRD", "SSP", "STN", "SVC", "SYP", "SZL",
		"THB", "TJS", "TMT", "TOP", "TRY", "TTD", "TWD", "TZS",
		"UAH", "USD", "USN", "UYU", "UZS", "VED", "VES", "WST", "XAD", "XCD", "XCG",
		"YER", "ZAR", "ZMW", "ZWG":
		return 2, true
	default:
		return 0, false
	}
}

func parseAmountMinor(amount, currency string) (int64, error) {
	digits, ok := currencyFractionDigits(currency)
	if !ok {
		return 0, errInvalidCurrency
	}

	amount = strings.TrimSpace(amount)
	var minor int64
	fraction := 0
	afterPoint := false
	for i := range len(amount) {
		c := amount[i]
		if c == '.' && !afterPoint && i > 0 && i+1 < len(amount) {
			afterPoint = true
			continue
		}
		if c < '0' || c > '9' {
			return 0, errInvalidAmount
		}
		if afterPoint {
			if fraction == digits {
				// Extra precision is allowed only if it needs no rounding.
				if c != '0' {
					return 0, errInvalidAmount
				}
				continue
			}
			fraction++
		}
		digit := int64(c - '0')
		if minor > (math.MaxInt64-digit)/10 {
			return 0, errInvalidAmount
		}
		minor = minor*10 + digit
	}
	if minor == 0 {
		return 0, errInvalidAmount
	}
	for ; fraction < digits; fraction++ {
		if minor > math.MaxInt64/10 {
			return 0, errInvalidAmount
		}
		minor *= 10
	}
	return minor, nil
}
