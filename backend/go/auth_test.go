package main

import (
	"strings"
	"testing"
)

func TestVerifyLegacyPassword(t *testing.T) {
	unicodeBoundary := strings.Repeat("é", 36)
	// Fixed bcrypt vectors from libxcrypt, independent of the Go verifier.
	for _, test := range []struct {
		name, password, wrong, hash string
	}{
		{"ASCII", "existing ASCII password", "existing ascii password",
			"$2a$10$ohwdg5sjccUwpycPXMBVdO1skV5/hogzAX1eiQo089d2MhdSC.Mv2"},
		{"72 bytes", unicodeBoundary, unicodeBoundary + "a",
			"$2a$10$ohwdg5sjccUwpycPXMBVdOBkmRFqm6nVmv.20pC1bKiMjBcaMDsm6"},
		{"73 bytes", unicodeBoundary + "a", unicodeBoundary + "b",
			"$2a$10$ohwdg5sjccUwpycPXMBVdOgVzsAD9WFvfiu2vSRKCWJIITCvK3skC"},
		{"64 code points", strings.Repeat("🔐", 64), strings.Repeat("🔐", 63) + "🔑",
			"$2a$10$ohwdg5sjccUwpycPXMBVdOgU5IpqZkAp4umn93pWEFnAwtzdM90R6"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if matches, upgrade := verifyPassword(test.hash, test.password); !matches || !upgrade {
				t.Fatal("could not verify existing password for upgrade")
			}
			if matches, upgrade := verifyPassword(test.hash, test.wrong); matches || upgrade {
				t.Fatal("accepted wrong password")
			}
		})
	}
}

func TestVerifyLegacyPasswordOutsideCurrentPolicy(t *testing.T) {
	// The early Spring registration policy accepted 12 UTF-16 code units.
	const hash = "$2a$10$ohwdg5sjccUwpycPXMBVdOB0oN.FOD7b85Pgo/5dLYKQOAwVA4q52"
	if matches, upgrade := verifyPassword(hash, "short password"); !matches || upgrade {
		t.Fatal("historical password must remain valid without a hash upgrade")
	}
}

func TestVerifyLegacyPasswordRejectsUnsupportedInputs(t *testing.T) {
	const password = "existing ASCII password"
	const hash = "$2a$10$ohwdg5sjccUwpycPXMBVdO1skV5/hogzAX1eiQo089d2MhdSC.Mv2"
	for _, test := range []struct {
		name, hash, password string
	}{
		{"different cost", "$2a$04$ohwdg5sjccUwpycPXMBVdOtvajSG/ECWFtPvGQKsk2aKh5KC8G5ea", password},
		{"different version", "$2y$" + hash[4:], password},
		{"extra data", hash + "A", password},
		{"noncanonical salt", strings.Replace(hash, "VdO", "VdP", 1), password},
		{"oversized input", "$2a$10$ohwdg5sjccUwpycPXMBVdOsts7cFL9/yOJxYAZ9srb4I89L0Y2GJm", strings.Repeat("🔐", 65)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if matches, _ := verifyPassword(test.hash, test.password); matches {
				t.Fatal("accepted unsupported credentials")
			}
		})
	}
}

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
