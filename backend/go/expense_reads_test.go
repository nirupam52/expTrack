package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestHistoryRejectsInvalidRequests(t *testing.T) {
	cursor := func(payload string) string {
		return base64.RawURLEncoding.EncodeToString([]byte(payload))
	}
	for _, tt := range []struct {
		name, query string
	}{
		{"query exceeds UTF-16 limit", "query=" + url.QueryEscape(strings.Repeat("𐐀", 251))},
		{"zero limit", "limit=0"},
		{"oversized limit", "limit=51"},
		{"noninteger limit", "limit=1.5"},
		{"unknown category", "categoryId=99"},
		{"category overflow", "categoryId=4294967297"},
		{"empty currency", "currency="},
		{"unknown currency", "currency=ZZZ"},
		{"lowercase currency", "currency=usd"},
		{"invalid date", "from=2025-02-29"},
		{"reversed dates", "from=2025-02-28&to=2025-02-27"},
		{"empty cursor", "cursor="},
		{"invalid base64", "cursor=ab%2B%2F"},
		{"oversized cursor", "cursor=" + strings.Repeat("a", 65)},
		{"invalid cursor date", "cursor=" + cursor("2025-02-29|1")},
		{"nonpositive cursor id", "cursor=" + cursor("2024-02-29|0")},
		{"cursor id overflow", "cursor=" + cursor("2024-02-29|2147483648")},
		{"extra cursor segment", "cursor=" + cursor("2024-02-29|1|2")},
		{"cursor with line break", "cursor=%0A" + cursor("2024-02-29|1")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/expenses?"+tt.query, nil)
			response := httptest.NewRecorder()
			(expenseAPI{}).history(response, request, ledgerUser{id: 1})
			if response.Code != http.StatusBadRequest {
				t.Fatalf("history status = %d, want %d", response.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestHistoryAcceptsValidBoundaryFilters(t *testing.T) {
	query := strings.Repeat("𐐀", 250)
	for _, tt := range []struct {
		name, limit string
		encoding    *base64.Encoding
		wantLimit   int
	}{
		{"default limit and raw cursor", "", base64.RawURLEncoding, 20},
		{"maximum limit and padded cursor", "50", base64.URLEncoding, 50},
	} {
		t.Run(tt.name, func(t *testing.T) {
			params := url.Values{
				"query":      {query},
				"limit":      {tt.limit},
				"categoryId": {"1"},
				"currency":   {"EUR"},
				"from":       {"2024-02-29"},
				"to":         {"2024-02-29"},
				"cursor":     {tt.encoding.EncodeToString([]byte("2024-02-29|02147483647"))},
			}
			filters, detail := parseHistoryFilters(params)
			if detail != "" {
				t.Fatalf("valid request rejected: %s", detail)
			}
			if filters.limit != tt.wantLimit || filters.phrase != `"`+query+`"` || filters.category != 1 || filters.currency != "EUR" {
				t.Fatalf("unexpected history filter values: %+v", filters)
			}
			if !filters.from.Valid || !filters.to.Valid || !filters.cursor.date.Valid ||
				filters.from.Time.Format(time.DateOnly) != "2024-02-29" || !filters.from.Time.Equal(filters.to.Time) ||
				!filters.from.Time.Equal(filters.cursor.date.Time) || filters.cursor.id != 2147483647 {
				t.Fatalf("unexpected date or cursor filters: %+v", filters)
			}
		})
	}
}

func TestHistorySearchPhrase(t *testing.T) {
	for _, tt := range []struct {
		name, input, want string
	}{
		{"blank", "\t\u2003\n", ""},
		{"punctuation only", ` -! " _ `, `"__exptrack_no_match__"`},
		{"phrase escapes query syntax", ` -"café" OR...東京 & Ⅳ/² `, `"café OR 東京 Ⅳ ²"`},
		{"combining marks and symbols split terms", "e\u0301—𐐀 💳٣", `"e 𐐀 ٣"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := historySearchPhrase(tt.input); got != tt.want {
				t.Fatalf("search phrase = %q, want %q", got, tt.want)
			}
		})
	}
}
