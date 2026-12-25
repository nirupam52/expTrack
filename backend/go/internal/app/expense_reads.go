package app

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (api expenseAPI) history(w http.ResponseWriter, r *http.Request, userID int64) {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		inputFailure(w, validationError{detail: "Invalid query parameters"})
		return
	}
	filters, err := parseHistoryFilters(params)
	if err != nil {
		inputFailure(w, err)
		return
	}

	page, err := api.ledger.history(r.Context(), userID, &filters)
	if err != nil {
		apiFailure(w, "read expense history", err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func parseHistoryFilters(params url.Values) (historyFilters, error) {
	filters := historyFilters{limit: 20}
	query := params.Get("query")
	if utf16Length(query) > 500 {
		return historyFilters{}, validationError{detail: "Query is too long"}
	}
	if raw := params.Get("limit"); raw != "" {
		limit, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
		if err != nil || limit < 1 || limit > 50 {
			return historyFilters{}, validationError{detail: "Limit must be between 1 and 50"}
		}
		filters.limit = int(limit)
	}
	if raw := params.Get("categoryId"); raw != "" {
		category, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
		if err != nil || !validCategory(int32(category)) {
			return historyFilters{}, validationError{detail: "Category is invalid"}
		}
		filters.category = int32(category)
	}
	if params.Has("currency") {
		filters.currency = params.Get("currency")
		if !validCurrency(filters.currency) {
			return historyFilters{}, validationError{detail: invalidCurrencyDetail}
		}
	}
	var err error
	filters.from, err = parseHistoryDate(params.Get("from"))
	if err != nil {
		return historyFilters{}, validationError{detail: "Start date is invalid"}
	}
	filters.to, err = parseHistoryDate(params.Get("to"))
	if err != nil {
		return historyFilters{}, validationError{detail: "End date is invalid"}
	}
	if filters.from.present && filters.to.present && filters.from.date.After(filters.to.date) {
		return historyFilters{}, validationError{detail: "Date range is invalid"}
	}
	if params.Has("cursor") {
		var ok bool
		filters.cursor, ok = decodeExpenseCursor(params.Get("cursor"))
		if !ok {
			return historyFilters{}, validationError{detail: "Cursor is invalid"}
		}
	}
	filters.search = strings.TrimSpace(query)
	return filters, nil
}

func parseHistoryDate(value string) (historyDate, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return historyDate{}, nil
	}
	date, err := time.Parse(time.DateOnly, value)
	return historyDate{date: date, present: err == nil}, err
}

func (api expenseAPI) dashboard(w http.ResponseWriter, r *http.Request, userID int64) {
	response, err := api.ledger.dashboard(r.Context(), userID)
	if err != nil {
		apiFailure(w, "read dashboard", err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}
