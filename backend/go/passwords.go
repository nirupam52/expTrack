package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	minPasswordRunes = 15
	maxPasswordRunes = 64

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

func verifyPassword(hash, password string) bool {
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
	validInput := validPassword(password)
	if !validInput {
		password = ""
	}
	// A missing or malformed hash takes the same Argon2id work as a real one
	// but cannot authenticate, regardless of the comparison result.
	actual := argon2.IDKey([]byte(password), salt[:], passwordTime, passwordMemory, passwordThreads, passwordKeySize)
	matches := subtle.ConstantTimeCompare(actual, expected[:]) == 1
	return matches && validHash && validInput
}
