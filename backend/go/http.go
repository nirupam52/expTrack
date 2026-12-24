package main

import (
	"encoding/json"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf16"
)

const maxRequestBody = 16 << 10

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != "application/json" {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return false
	}
	body := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err := body.Decode(dst); err != nil || body.Decode(&struct{}{}) != io.EOF {
		badRequest(w, "Request body is invalid")
		return false
	}
	return true
}

func badRequest(w http.ResponseWriter, detail string) {
	writeJSON(w, http.StatusBadRequest, struct {
		Detail string `json:"detail"`
	}{Detail: detail})
}

func apiFailure(w http.ResponseWriter, operation string, err error) {
	log.Printf("%s failed (%T)", operation, err)
	w.WriteHeader(http.StatusInternalServerError)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// Jakarta @Size counts UTF-16 code units rather than bytes or runes.
func utf16Length(value string) int {
	length := 0
	for _, r := range value {
		length += utf16.RuneLen(r)
	}
	return length
}

func javaTrim(value string) string {
	return strings.TrimFunc(value, func(r rune) bool { return r <= ' ' })
}

// Java String.isBlank treats nonbreaking spaces as ordinary characters.
func javaBlank(value string) bool {
	return strings.IndexFunc(value, func(r rune) bool {
		switch r {
		case '\u00a0', '\u0085', '\u2007', '\u202f':
			return true
		case '\u001c', '\u001d', '\u001e', '\u001f':
			return false
		default:
			return !unicode.IsSpace(r)
		}
	}) < 0
}
