package main

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type expensePage struct {
	Items      []expense `json:"items"`
	NextCursor *string   `json:"nextCursor"`
}

type historyFilters struct {
	limit    int
	phrase   string
	noMatch  bool
	category int32
	currency string
	from, to pgtype.Date
	cursor   expenseCursor
}

type expenseCursor struct {
	date pgtype.Date
	id   int32
}

func (api expenseAPI) history(w http.ResponseWriter, r *http.Request, userID int64) {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		badRequest(w, "Invalid query parameters")
		return
	}
	filters, detail := parseHistoryFilters(params)
	if detail != "" {
		badRequest(w, detail)
		return
	}
	if filters.noMatch {
		writeJSON(w, http.StatusOK, expensePage{Items: []expense{}})
		return
	}

	// Include only active predicates so they remain indexable even with generic plans.
	var query strings.Builder
	query.WriteString("SELECT " + expenseColumns + " FROM expenses WHERE user_id = $1")
	args := make([]any, 2, 9)
	args[0], args[1] = userID, filters.limit+1
	parameter := func(value any) string {
		args = append(args, value)
		return "$" + strconv.Itoa(len(args))
	}
	if filters.phrase != "" {
		query.WriteString(` AND to_tsvector(
			'simple'::regconfig,
			coalesce(title, '') || ' ' || coalesce(note, '')
		) @@ websearch_to_tsquery('simple'::regconfig, ` + parameter(filters.phrase) + ")")
	}
	if filters.category != 0 {
		query.WriteString(" AND category_id = " + parameter(filters.category))
	}
	if filters.currency != "" {
		query.WriteString(" AND currency = " + parameter(filters.currency))
	}
	if filters.from.Valid {
		query.WriteString(" AND expense_date >= " + parameter(filters.from))
	}
	if filters.to.Valid {
		query.WriteString(" AND expense_date <= " + parameter(filters.to))
	}
	if filters.cursor.date.Valid {
		query.WriteString(" AND (expense_date, id) < (" + parameter(filters.cursor.date) + ", " + parameter(filters.cursor.id) + ")")
	}
	query.WriteString(" ORDER BY expense_date DESC, id DESC LIMIT $2")

	rows, err := api.pool.Query(r.Context(), query.String(), args...)
	if err != nil {
		apiFailure(w, "query expense history", err)
		return
	}
	items, err := pgx.AppendRows([]expense{}, rows, scanExpense)
	if err != nil {
		apiFailure(w, "read expense history", err)
		return
	}
	page := expensePage{Items: items}
	if len(items) > filters.limit {
		page.Items = items[:filters.limit]
		last := page.Items[filters.limit-1]
		cursor := base64.RawURLEncoding.EncodeToString([]byte(last.Date + "|" + strconv.FormatInt(int64(last.ID), 10)))
		page.NextCursor = &cursor
	}
	writeJSON(w, http.StatusOK, page)
}

func parseHistoryFilters(params url.Values) (historyFilters, string) {
	filters := historyFilters{limit: 20}
	query := params.Get("query")
	if utf16Length(query) > 500 {
		return filters, "Query is too long"
	}
	if raw := params.Get("limit"); raw != "" {
		limit, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
		if err != nil || limit < 1 || limit > 50 {
			return filters, "Limit must be between 1 and 50"
		}
		filters.limit = int(limit)
	}
	if raw := params.Get("categoryId"); raw != "" {
		category, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
		if err != nil || !validCategory(int32(category)) {
			return filters, "Category is invalid"
		}
		filters.category = int32(category)
	}
	if params.Has("currency") {
		filters.currency = params.Get("currency")
		if !validCurrency(filters.currency) {
			return filters, "Currency is invalid"
		}
	}
	var err error
	filters.from, err = parseHistoryDate(params.Get("from"))
	if err != nil {
		return filters, "Start date is invalid"
	}
	filters.to, err = parseHistoryDate(params.Get("to"))
	if err != nil {
		return filters, "End date is invalid"
	}
	if filters.from.Valid && filters.to.Valid && filters.from.Time.After(filters.to.Time) {
		return filters, "Date range is invalid"
	}
	if params.Has("cursor") {
		var ok bool
		filters.cursor, ok = decodeExpenseCursor(params.Get("cursor"))
		if !ok {
			return filters, "Cursor is invalid"
		}
	}
	if query = strings.TrimSpace(query); query != "" {
		filters.phrase = historySearchPhrase(query)
		filters.noMatch = filters.phrase == ""
	}
	return filters, ""
}

func parseHistoryDate(value string) (pgtype.Date, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return pgtype.Date{}, nil
	}
	date, err := time.Parse(time.DateOnly, value)
	return pgtype.Date{Time: date, Valid: err == nil}, err
}

func decodeExpenseCursor(value string) (expenseCursor, bool) {
	if len(value) > 64 || strings.ContainsAny(value, "\r\n") {
		return expenseCursor{}, false
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(value)
	if err != nil {
		return expenseCursor{}, false
	}
	dateText, idText, ok := strings.Cut(string(data), "|")
	if !ok {
		return expenseCursor{}, false
	}
	date, dateErr := time.Parse(time.DateOnly, dateText)
	id, idErr := strconv.ParseInt(idText, 10, 32)
	if dateErr != nil || idErr != nil || id <= 0 {
		return expenseCursor{}, false
	}
	return expenseCursor{date: pgtype.Date{Time: date, Valid: true}, id: int32(id)}, true
}

func historySearchPhrase(value string) string {
	var phrase strings.Builder
	separator := false
	for _, r := range value {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			separator = true
			continue
		}
		if phrase.Len() == 0 {
			phrase.Grow(len(value) + 2)
			phrase.WriteByte('"')
		} else if separator {
			phrase.WriteByte(' ')
		}
		phrase.WriteRune(r)
		separator = false
	}
	if phrase.Len() != 0 {
		phrase.WriteByte('"')
	}
	return phrase.String()
}

type dashboardResponse struct {
	Month          string              `json:"month"`
	Currencies     []dashboardCurrency `json:"currencies"`
	RecentExpenses []expense           `json:"recentExpenses"`
}

type dashboardCurrency struct {
	Currency       string              `json:"currency"`
	FractionDigits int                 `json:"fractionDigits"`
	TotalMinor     string              `json:"totalMinor"`
	Categories     []dashboardCategory `json:"categories"`
}

type dashboardCategory struct {
	CategoryID  int32  `json:"categoryId"`
	AmountMinor string `json:"amountMinor"`
}

const dashboardTotalsSQL = `
	SELECT currency, category_id, category_minor::text,
		(SUM(category_minor) OVER (PARTITION BY currency))::text
	FROM (
		SELECT currency, category_id, SUM(amount_minor) AS category_minor
		FROM expenses
		WHERE user_id = $1 AND expense_date >= $2 AND expense_date < $3
		GROUP BY currency, category_id
	) AS grouped
	ORDER BY currency, grouped.category_minor DESC, category_id`

func (api expenseAPI) dashboard(w http.ResponseWriter, r *http.Request, userID int64) {
	ctx := r.Context()
	now := time.Now().UTC()
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	response := dashboardResponse{Month: month.Format("2006-01"), Currencies: []dashboardCurrency{}}
	rows, err := api.pool.Query(ctx, dashboardTotalsSQL, userID,
		pgtype.Date{Time: month, Valid: true}, pgtype.Date{Time: month.AddDate(0, 1, 0), Valid: true})
	if err != nil {
		apiFailure(w, "query dashboard totals", err)
		return
	}
	var currency, total string
	var category dashboardCategory
	_, err = pgx.ForEachRow(rows, []any{&currency, &category.CategoryID, &category.AmountMinor, &total}, func() error {
		last := len(response.Currencies) - 1
		if last < 0 || response.Currencies[last].Currency != currency {
			digits, ok := currencyFractionDigits(currency)
			if !ok {
				return fmt.Errorf("unsupported recorded currency %q", currency)
			}
			response.Currencies = append(response.Currencies, dashboardCurrency{
				Currency: currency, FractionDigits: digits, TotalMinor: total,
			})
			last++
		}
		breakdown := &response.Currencies[last]
		breakdown.Categories = append(breakdown.Categories, category)
		return nil
	})
	if err != nil {
		apiFailure(w, "read dashboard totals", err)
		return
	}

	rows, err = api.pool.Query(ctx, "SELECT "+expenseColumns+` FROM expenses
		WHERE user_id = $1 ORDER BY expense_date DESC, id DESC LIMIT 5`, userID)
	if err != nil {
		apiFailure(w, "query recent expenses", err)
		return
	}
	response.RecentExpenses, err = pgx.AppendRows([]expense{}, rows, scanExpense)
	if err != nil {
		apiFailure(w, "read recent expenses", err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}
