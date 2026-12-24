package main

import (
	"errors"
	"math"
)

var (
	errInvalidCurrency = errors.New("Currency is invalid")
	errInvalidAmount   = errors.New("Amount is invalid")
)

func validCurrency(code string) bool {
	_, ok := currencyFractionDigits(code)
	return ok
}

// currencyFractionDigits mirrors java.util.Currency in Temurin 21. A code
// can be valid without defining a minor unit (indicated by -1).
func currencyFractionDigits(code string) (int, bool) {
	switch code {
	case "ADP", "BEF", "BIF", "BYB", "BYR", "CLP", "DJF", "ESP", "GNF",
		"GRD", "ISK", "ITL", "JPY", "KMF", "KRW", "LUF", "MGF", "PYG", "PTE", "ROL", "RWF",
		"TPE", "TRL", "UGX", "UYI", "VND", "VUV", "XAF", "XOF", "XPF":
		return 0, true
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3, true
	case "CLF":
		return 4, true
	case "XAG", "XAU", "XBA", "XBB", "XBC", "XBD", "XDR", "XFO", "XFU", "XPD", "XPT", "XSU", "XTS", "XUA", "XXX":
		return -1, true
	case "AED", "AFA", "AFN", "ALL", "AMD", "ANG", "AOA", "ARS", "ATS", "AUD", "AWG", "AYM", "AZM", "AZN",
		"BAM", "BBD", "BDT", "BGL", "BGN", "BMD", "BND", "BOB", "BOV", "BRL", "BSD", "BTN", "BWP", "BYN", "BZD",
		"CAD", "CDF", "CHE", "CHF", "CHW", "CNY", "COP", "COU", "CRC", "CSD", "CUC", "CUP", "CVE", "CYP", "CZK",
		"DEM", "DKK", "DOP", "DZD",
		"EEK", "EGP", "ERN", "ETB", "EUR",
		"FIM", "FJD", "FKP", "FRF",
		"GBP", "GEL", "GHC", "GHS", "GIP", "GMD", "GTQ", "GWP", "GYD",
		"HKD", "HNL", "HRK", "HTG", "HUF",
		"IDR", "IEP", "ILS", "INR", "IRR",
		"JMD",
		"KES", "KGS", "KHR", "KPW", "KYD", "KZT",
		"LAK", "LBP", "LKR", "LRD", "LSL", "LTL", "LVL",
		"MAD", "MDL", "MGA", "MKD", "MMK", "MNT", "MOP", "MRO", "MRU", "MTL", "MUR", "MVR", "MWK", "MXN", "MXV", "MYR", "MZM", "MZN",
		"NAD", "NGN", "NIO", "NLG", "NOK", "NPR", "NZD",
		"PAB", "PEN", "PGK", "PHP", "PKR", "PLN",
		"QAR",
		"RON", "RSD", "RUB", "RUR",
		"SAR", "SBD", "SCR", "SDD", "SDG", "SEK", "SGD", "SHP", "SIT", "SKK", "SLE", "SLL", "SOS", "SRD", "SRG", "SSP", "STD", "STN", "SVC", "SYP", "SZL",
		"THB", "TJS", "TMM", "TMT", "TOP", "TRY", "TTD", "TWD", "TZS",
		"UAH", "USD", "USN", "USS", "UYU", "UZS",
		"VEB", "VED", "VEF", "VES",
		"WST",
		"XAD", "XCD", "XCG",
		"YER", "YUM",
		"ZAR", "ZMK", "ZMW", "ZWD", "ZWG", "ZWL", "ZWN", "ZWR":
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
	if digits < 0 {
		return 0, errInvalidAmount
	}

	amount = javaTrim(amount)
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
