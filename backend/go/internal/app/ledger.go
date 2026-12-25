package app

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const expenseColumns = "id, title, amount_minor, category_id, expense_date, currency, note"

var errExpenseNotFound = errors.New("expense not found")

type ledgerStore struct {
	pool *pgxpool.Pool
}

type expense struct {
	ID             int32   `json:"id"`
	Title          string  `json:"title"`
	AmountMinor    int64   `json:"amountMinor,string"`
	CategoryID     int32   `json:"categoryId"`
	Date           string  `json:"date"`
	Currency       string  `json:"currency"`
	FractionDigits int     `json:"fractionDigits"`
	Note           *string `json:"note"`
}

type expenseValues struct {
	title       string
	amountMinor int64
	categoryID  int32
	date        time.Time
	note        *string
}

func scanExpense(row pgx.CollectableRow) (expense, error) {
	var item expense
	var date time.Time
	if err := row.Scan(&item.ID, &item.Title, &item.AmountMinor, &item.CategoryID, &date, &item.Currency, &item.Note); err != nil {
		return item, err
	}
	var err error
	item.FractionDigits, err = recordedFractionDigits(item.Currency)
	if err != nil {
		return item, err
	}
	item.Date = date.Format(time.DateOnly)
	return item, nil
}

func (s ledgerStore) create(ctx context.Context, userID int64, values expenseValues, currency string) (expense, error) {
	rows, err := s.pool.Query(ctx, `
		INSERT INTO expenses (user_id, title, amount_minor, category_id, expense_date, currency, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+expenseColumns, userID, values.title, values.amountMinor, values.categoryID, values.date, currency, values.note)
	if err != nil {
		return expense{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanExpense)
}

func (s ledgerStore) recordedCurrency(ctx context.Context, userID int64, id int32) (string, error) {
	var currency string
	err := s.pool.QueryRow(ctx, `SELECT currency FROM expenses WHERE id = $1 AND user_id = $2`, id, userID).Scan(&currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errExpenseNotFound
	}
	return currency, err
}

func (s ledgerStore) update(ctx context.Context, userID int64, id int32, values expenseValues) (expense, error) {
	rows, err := s.pool.Query(ctx, `
		UPDATE expenses SET title = $3, amount_minor = $4, category_id = $5, expense_date = $6, note = $7
		WHERE id = $1 AND user_id = $2
		RETURNING `+expenseColumns, id, userID, values.title, values.amountMinor, values.categoryID, values.date, values.note)
	if err != nil {
		return expense{}, err
	}
	item, err := pgx.CollectExactlyOneRow(rows, scanExpense)
	if errors.Is(err, pgx.ErrNoRows) {
		return expense{}, errExpenseNotFound
	}
	return item, err
}

func (s ledgerStore) delete(ctx context.Context, userID int64, id int32) error {
	result, err := s.pool.Exec(ctx, `DELETE FROM expenses WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return errExpenseNotFound
	}
	return nil
}

type expensePage struct {
	Items      []expense `json:"items"`
	NextCursor *string   `json:"nextCursor"`
}

type historyFilters struct {
	limit    int
	search   string
	category int32
	currency string
	from, to historyDate
	cursor   expenseCursor
}

type historyDate struct {
	date    time.Time
	present bool
}

type expenseCursor struct {
	date time.Time
	id   int32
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
	return expenseCursor{date: date, id: int32(id)}, true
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

func (s ledgerStore) history(ctx context.Context, userID int64, filters *historyFilters) (expensePage, error) {
	var phrase string
	if filters.search != "" {
		phrase = historySearchPhrase(filters.search)
		if phrase == "" {
			return expensePage{Items: []expense{}}, nil
		}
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
	if phrase != "" {
		query.WriteString(` AND to_tsvector(
			'simple'::regconfig,
			coalesce(title, '') || ' ' || coalesce(note, '')
		) @@ websearch_to_tsquery('simple'::regconfig, ` + parameter(phrase) + ")")
	}
	if filters.category != 0 {
		query.WriteString(" AND category_id = " + parameter(filters.category))
	}
	if filters.currency != "" {
		query.WriteString(" AND currency = " + parameter(filters.currency))
	}
	if filters.from.present {
		query.WriteString(" AND expense_date >= " + parameter(pgtype.Date{Time: filters.from.date, Valid: true}))
	}
	if filters.to.present {
		query.WriteString(" AND expense_date <= " + parameter(pgtype.Date{Time: filters.to.date, Valid: true}))
	}
	if filters.cursor.id != 0 {
		date := pgtype.Date{Time: filters.cursor.date, Valid: true}
		query.WriteString(" AND (expense_date, id) < (" + parameter(date) + ", " + parameter(filters.cursor.id) + ")")
	}
	query.WriteString(" ORDER BY expense_date DESC, id DESC LIMIT $2")

	rows, err := s.pool.Query(ctx, query.String(), args...)
	if err != nil {
		return expensePage{}, err
	}
	items, err := pgx.AppendRows([]expense{}, rows, scanExpense)
	if err != nil {
		return expensePage{}, err
	}
	page := expensePage{Items: items}
	if len(items) > filters.limit {
		page.Items = items[:filters.limit]
		last := &page.Items[filters.limit-1]
		cursor := base64.RawURLEncoding.EncodeToString([]byte(last.Date + "|" + strconv.FormatInt(int64(last.ID), 10)))
		page.NextCursor = &cursor
	}
	return page, nil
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

func (s ledgerStore) dashboard(ctx context.Context, userID int64) (dashboardResponse, error) {
	now := time.Now().UTC()
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	response := dashboardResponse{Month: month.Format("2006-01"), Currencies: []dashboardCurrency{}}
	rows, err := s.pool.Query(ctx, dashboardTotalsSQL, userID,
		pgtype.Date{Time: month, Valid: true}, pgtype.Date{Time: month.AddDate(0, 1, 0), Valid: true})
	if err != nil {
		return dashboardResponse{}, err
	}
	var currency, total string
	var category dashboardCategory
	_, err = pgx.ForEachRow(rows, []any{&currency, &category.CategoryID, &category.AmountMinor, &total}, func() error {
		last := len(response.Currencies) - 1
		if last < 0 || response.Currencies[last].Currency != currency {
			digits, err := recordedFractionDigits(currency)
			if err != nil {
				return err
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
		return dashboardResponse{}, err
	}

	rows, err = s.pool.Query(ctx, "SELECT "+expenseColumns+` FROM expenses
		WHERE user_id = $1 ORDER BY expense_date DESC, id DESC LIMIT 5`, userID)
	if err != nil {
		return dashboardResponse{}, err
	}
	response.RecentExpenses, err = pgx.AppendRows([]expense{}, rows, scanExpense)
	return response, err
}
