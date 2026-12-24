package main

import (
	"strings"
	"testing"
)

func TestCanonicalEmail(t *testing.T) {
	for _, test := range []struct {
		input string
		want  string
	}{
		{"First.O'Name+TAG@Mail.EXAMPLE.com", "first.o'name+tag@mail.example.com"},
		{"_@example.com", "_@example.com"},
		{".first@example.com", ""},
		{"first..last@example.com", ""},
		{"first'@example.com", ""},
		{"first!last@example.com", ""},
		{"first@example", ""},
		{"first@example..com", ""},
		{"fırst@example.com", ""},
		{" first@example.com", ""},
		{"first@example.com\n", ""},
		{strings.Repeat("a", 242) + "@example.com", strings.Repeat("a", 242) + "@example.com"},
		{strings.Repeat("a", 243) + "@example.com", ""},
	} {
		if got := canonicalEmail(test.input); got != test.want {
			t.Errorf("canonicalEmail(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}
