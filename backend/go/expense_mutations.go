package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type expenseInput struct {
	Title      string  `json:"title"`
	Amount     string  `json:"amount"`
	CategoryID *int32  `json:"categoryId"`
	Date       string  `json:"date"`
	Note       *string `json:"note"`
	Currency   *string `json:"currency"`
}

func readExpense(w http.ResponseWriter, r *http.Request) (expenseInput, time.Time, error) {
	var input expenseInput
	if err := readJSON(w, r, &input); err != nil {
		return expenseInput{}, time.Time{}, err
	}
	date, err := input.normalize()
	return input, date, err
}

func (input *expenseInput) normalize() (time.Time, error) {
	title := strings.TrimSpace(input.Title)
	var detail string
	switch {
	case title == "":
		detail = "Title is required"
	case strings.ContainsRune(title, 0):
		detail = "Title contains a NUL character"
	case utf16Length(input.Title) > 120:
		detail = "Title is too long"
	case strings.TrimSpace(input.Amount) == "":
		detail = "Amount is required"
	case utf16Length(input.Amount) > 30:
		detail = "Amount is too long"
	case input.CategoryID == nil || !validCategory(*input.CategoryID):
		detail = "Category is invalid"
	case input.Note != nil && strings.ContainsRune(*input.Note, 0):
		detail = "Note contains a NUL character"
	case input.Note != nil && utf16Length(*input.Note) > 500:
		detail = "Note is too long"
	case input.Currency != nil && utf16Length(*input.Currency) > 3:
		detail = "Currency is invalid"
	}
	if detail != "" {
		return time.Time{}, errors.New(detail)
	}
	date, err := time.Parse(time.DateOnly, strings.TrimSpace(input.Date))
	if err != nil {
		return time.Time{}, errors.New("Date is invalid")
	}
	input.Title = title
	if input.Note != nil {
		note := strings.TrimSpace(*input.Note)
		if note == "" {
			input.Note = nil
		} else {
			*input.Note = note
		}
	}
	return date, nil
}

func badExpenseAmount(w http.ResponseWriter, err error) {
	if errors.Is(err, errInvalidCurrency) {
		badRequest(w, "Currency is invalid")
		return
	}
	badRequest(w, "Amount is invalid")
}

func expensePathID(w http.ResponseWriter, r *http.Request) (int32, bool) {
	value := r.PathValue("expenseId")
	id, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		badRequest(w, "Expense ID is invalid")
		return 0, false
	}
	return int32(id), true
}

func (api expenseAPI) create(w http.ResponseWriter, r *http.Request, userID int64) {
	input, date, err := readExpense(w, r)
	if err != nil {
		inputFailure(w, err)
		return
	}
	ctx := r.Context()
	var currency string
	if input.Currency != nil {
		currency = *input.Currency
	} else {
		currency, err = accountCurrency(ctx, api.pool, userID)
		if err != nil {
			accountFailure(w, r, api.sessions, err)
			return
		}
	}
	amount, err := parseAmountMinor(input.Amount, currency)
	if err != nil {
		badExpenseAmount(w, err)
		return
	}
	rows, err := api.pool.Query(ctx, `
		INSERT INTO expenses (user_id, title, amount_minor, category_id, expense_date, currency, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+expenseColumns, userID, input.Title, amount, *input.CategoryID, date, currency, input.Note)
	if err != nil {
		apiFailure(w, "create expense", err)
		return
	}
	created, err := pgx.CollectExactlyOneRow(rows, scanExpense)
	if err != nil {
		apiFailure(w, "create expense", err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (api expenseAPI) update(w http.ResponseWriter, r *http.Request, userID int64) {
	id, ok := expensePathID(w, r)
	if !ok {
		return
	}
	input, date, err := readExpense(w, r)
	if err != nil {
		inputFailure(w, err)
		return
	}
	ctx := r.Context()
	var currency string
	err = api.pool.QueryRow(ctx, `SELECT currency FROM expenses WHERE id = $1 AND user_id = $2`, id, userID).Scan(&currency)
	if errors.Is(err, pgx.ErrNoRows) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		apiFailure(w, "read expense currency", err)
		return
	}
	amount, err := parseAmountMinor(input.Amount, currency)
	if err != nil {
		badExpenseAmount(w, err)
		return
	}
	rows, err := api.pool.Query(ctx, `
		UPDATE expenses SET title = $3, amount_minor = $4, category_id = $5, expense_date = $6, note = $7
		WHERE id = $1 AND user_id = $2
		RETURNING `+expenseColumns, id, userID, input.Title, amount, *input.CategoryID, date, input.Note)
	if err != nil {
		apiFailure(w, "update expense", err)
		return
	}
	updated, err := pgx.CollectExactlyOneRow(rows, scanExpense)
	if errors.Is(err, pgx.ErrNoRows) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		apiFailure(w, "update expense", err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (api expenseAPI) delete(w http.ResponseWriter, r *http.Request, userID int64) {
	id, ok := expensePathID(w, r)
	if !ok {
		return
	}
	result, err := api.pool.Exec(r.Context(), `DELETE FROM expenses WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		apiFailure(w, "delete expense", err)
		return
	}
	if result.RowsAffected() == 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
