package main

import (
	"math"
	"testing"
)

func TestValidCurrency(t *testing.T) {
	for _, tt := range []struct {
		code string
		want bool
	}{
		{"USD", true}, {"JPY", true}, {"BHD", true}, {"IRR", true}, {"UYW", true}, {"HRK", true}, {"PTE", true},
		{"XAU", false}, {"XTS", false}, {"XXX", false}, {"ZZZ", false}, {"usd", false},
	} {
		if got := validCurrency(tt.code); got != tt.want {
			t.Errorf("validCurrency(%q) = %v; want %v", tt.code, got, tt.want)
		}
	}
}

func TestParseAmountMinor(t *testing.T) {
	for _, tt := range []struct {
		name     string
		amount   string
		currency string
		want     int64
	}{
		{"whole units", "500", "JPY", 500},
		{"two fraction digits", "12.34", "USD", 1234},
		{"three fraction digits", "12.345", "BHD", 12345},
		{"four fraction digits", "12.3456", "CLF", 123456},
		{"four fraction digits for UYW", "0.0001", "UYW", 1},
		{"ISO scale for IRR", "12.34", "IRR", 1234},
		{"recorded Croatian kuna", "12.34", "HRK", 1234},
		{"recorded Portuguese escudo", "12", "PTE", 12},
		{"pads fraction", "1.2", "CLF", 12000},
		{"pads whole amount", "1", "USD", 100},
		{"smallest unit", "0.0001", "CLF", 1},
		{"trims surrounding whitespace", "\t 12.34\r\n", "USD", 1234},
		{"trims nonbreaking spaces", "\u00a01.00\u00a0", "USD", 100},
		{"extra zero fraction", "00012.34000", "USD", 1234},
		{"whole currency zero fraction", "12.000", "JPY", 12},
		{"maximum amount", "92233720368547758.070", "USD", math.MaxInt64},
		{"maximum whole units", "9223372036854775807", "JPY", math.MaxInt64},
	} {
		t.Run(tt.name, func(t *testing.T) {
			amount, err := parseAmountMinor(tt.amount, tt.currency)
			if amount != tt.want || err != nil {
				t.Errorf("parseAmountMinor(%q, %q) = (%d, %v); want (%d, nil)", tt.amount, tt.currency, amount, err, tt.want)
			}
		})
	}
}

func TestParseAmountMinorRejectsInvalidInput(t *testing.T) {
	for _, tt := range []struct {
		name     string
		amount   string
		currency string
		want     error
	}{
		{"unknown currency takes precedence", "abc", "ZZZ", errInvalidCurrency},
		{"lowercase currency", "1", "usd", errInvalidCurrency},
		{"no minor unit defined", "1", "XAU", errInvalidCurrency},
		{"excess precision for recorded Portuguese escudo", "1.01", "PTE", errInvalidAmount},
		{"zero", "0.000", "USD", errInvalidAmount},
		{"negative", "-1", "USD", errInvalidAmount},
		{"too precise for whole units", "1.01", "JPY", errInvalidAmount},
		{"too precise for cents", "12.345", "USD", errInvalidAmount},
		{"too precise for thousandths", "12.3456", "BHD", errInvalidAmount},
		{"too precise for ten thousandths", "0.00001", "CLF", errInvalidAmount},
		{"whole overflow", "9223372036854775808", "JPY", errInvalidAmount},
		{"fraction overflow", "92233720368547758.08", "USD", errInvalidAmount},
		{"padding overflow", "92233720368547759", "USD", errInvalidAmount},
		{"empty", "", "USD", errInvalidAmount},
		{"nondecimal", "abc", "USD", errInvalidAmount},
		{"explicit sign", "+1", "USD", errInvalidAmount},
		{"exponent", "1e2", "USD", errInvalidAmount},
		{"missing integer digits", ".5", "USD", errInvalidAmount},
		{"missing fraction digits", "1.", "USD", errInvalidAmount},
		{"two decimal points", "1.0.1", "USD", errInvalidAmount},
		{"group separator", "1,000.00", "USD", errInvalidAmount},
		{"interior space", "1 00.00", "USD", errInvalidAmount},
		{"non-ASCII digits", "١.٢", "USD", errInvalidAmount},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parseAmountMinor(tt.amount, tt.currency); err != tt.want {
				t.Errorf("parseAmountMinor(%q, %q) got error %v; want %v", tt.amount, tt.currency, err, tt.want)
			}
		})
	}
}
