package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

const (
	minPasswordRunes = 15
	maxPasswordRunes = 64
	bcryptMaxBytes   = 72

	// 19 MiB, two passes, one lane: the OWASP Argon2id minimum.
	passwordMemory   = 19 * 1024
	passwordTime     = 2
	passwordThreads  = 1
	passwordSaltSize = 16
	passwordKeySize  = 32
)

var (
	passwordHashPrefix = fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$", argon2.Version, passwordMemory, passwordTime, passwordThreads)
	passwordHashBase64 = base64.RawStdEncoding.Strict()
	// Spring and the Go auth preview both wrote $2a$ at cost 10. Check
	// canonical bcrypt base64, including the unused bits in the last digits.
	legacyPasswordHash = regexp.MustCompile(`^\$2a\$10\$[./A-Za-z0-9]{21}[.Oeu][./A-Za-z0-9]{30}[.CGKOSWaeimquy26]$`)
)

func validPassword(password string) bool {
	if len(password) < minPasswordRunes || len(password) > maxPasswordRunes*utf8.UTFMax || !utf8.ValidString(password) {
		return false
	}
	length := utf8.RuneCountInString(password)
	return length >= minPasswordRunes && length <= maxPasswordRunes
}

func hashPassword(password string) string {
	var salt [passwordSaltSize]byte
	rand.Read(salt[:]) // crypto/rand terminates the process if the system RNG fails.
	key := argon2.IDKey([]byte(password), salt[:], passwordTime, passwordMemory, passwordThreads, passwordKeySize)
	var buffer [128]byte
	encoded := append(buffer[:0], passwordHashPrefix...)
	encoded = passwordHashBase64.AppendEncode(encoded, salt[:])
	encoded = append(encoded, '$')
	return string(passwordHashBase64.AppendEncode(encoded, key))
}

func verifyPassword(hash, password string) (matches, upgrade bool) {
	if len(hash) == 60 && legacyPasswordHash.MatchString(hash) {
		validInput := password != "" && len(password) <= maxPasswordRunes*utf8.UTFMax && utf8.ValidString(password)
		if !validInput {
			password = ""
		}
		matches = bcrypt.CompareHashAndPassword([]byte(hash), legacyPasswordInput(password)) == nil && validInput
		// Older Spring releases used different length rules. Keep their
		// credentials usable until changed if Argon2id would reject them.
		return matches, matches && validPassword(password)
	}

	validInput := validPassword(password)
	if !validInput {
		password = ""
	}

	var salt [passwordSaltSize]byte
	var expected [passwordKeySize]byte
	fields, validPrefix := strings.CutPrefix(hash, passwordHashPrefix)
	validHash := false
	if validPrefix {
		saltField, keyField, _ := strings.Cut(fields, "$")
		// Only accept this application's fixed-cost PHC format. Never let stored
		// parameters, lengths, or malformed values control Argon2id work.
		if len(saltField) == passwordHashBase64.EncodedLen(len(salt)) && len(keyField) == passwordHashBase64.EncodedLen(len(expected)) {
			saltLen, saltErr := passwordHashBase64.Decode(salt[:], []byte(saltField))
			keyLen, keyErr := passwordHashBase64.Decode(expected[:], []byte(keyField))
			validHash = saltErr == nil && keyErr == nil && saltLen == len(salt) && keyLen == len(expected)
		}
	}
	// Missing and malformed hashes still take one bounded Argon2id check,
	// but cannot authenticate regardless of the comparison result.
	actual := argon2.IDKey([]byte(password), salt[:], passwordTime, passwordMemory, passwordThreads, passwordKeySize)
	matches = subtle.ConstantTimeCompare(actual, expected[:]) == 1
	return matches && validHash && validInput, false
}

func legacyPasswordInput(password string) []byte {
	if len(password) <= bcryptMaxBytes {
		return []byte(password)
	}
	// Both legacy writers fed the lowercase hexadecimal SHA-256 digest to
	// bcrypt for inputs over 72 UTF-8 bytes.
	digest := sha256.Sum256([]byte(password))
	var encoded [sha256.Size * 2]byte
	hex.Encode(encoded[:], digest[:])
	return encoded[:]
}
