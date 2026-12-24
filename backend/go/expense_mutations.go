package main

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

type expenseMutationRequest struct {
	Title      string  `json:"title"`
	Amount     string  `json:"amount"`
	CategoryID *int32  `json:"categoryId"`
	Date       string  `json:"date"`
	Note       *string `json:"note"`
	Currency   *string `json:"currency"`
}

func decodeExpenseMutation(w http.ResponseWriter, r *http.Request) (*expenseMutationRequest, time.Time) {
	var input expenseMutationRequest
	if !decodeJSON(w, r, &input) {
		return nil, time.Time{}
	}
	title := javaTrim(input.Title)
	dateText := javaTrim(input.Date)
	if title == "" || javaBlank(input.Title) || utf16Length(input.Title) > 120 ||
		javaBlank(input.Amount) || utf16Length(input.Amount) > 30 ||
		input.CategoryID == nil || dateText == "" ||
		(input.Note != nil && utf16Length(*input.Note) > 500) ||
		(input.Currency != nil && utf16Length(*input.Currency) > 3) {
		badRequest(w, "Invalid request content.")
		return nil, time.Time{}
	}
	date, err := time.Parse(time.DateOnly, dateText)
	if err != nil {
		badRequest(w, "Failed to read request")
		return nil, time.Time{}
	}
	input.Title = title
	if input.Note != nil {
		if javaBlank(*input.Note) {
			input.Note = nil
		} else {
			*input.Note = javaTrim(*input.Note)
		}
	}
	return &input, date
}

func (input *expenseMutationRequest) amountMinor(w http.ResponseWriter, currency string) (int64, bool) {
	if !validCategory(*input.CategoryID) {
		badRequest(w, "Category is invalid")
		return 0, false
	}
	amount, err := parseAmountMinor(input.Amount, currency)
	if err != nil {
		badRequest(w, err.Error())
		return 0, false
	}
	return amount, true
}

func expensePathID(w http.ResponseWriter, r *http.Request) (int32, bool) {
	value := r.PathValue("expenseId")
	id, err := strconv.ParseInt(javaTrim(value), 10, 32)
	if err != nil {
		badRequest(w, "Expense ID is invalid")
		return 0, false
	}
	return int32(id), true
}

func (api expenseAPI) create(w http.ResponseWriter, r *http.Request, user ledgerUser) {
	input, date := decodeExpenseMutation(w, r)
	if input == nil {
		return
	}
	currency := user.currency
	if input.Currency != nil {
		currency = *input.Currency
	}
	amount, ok := input.amountMinor(w, currency)
	if !ok {
		return
	}
	rows, err := api.pool.Query(r.Context(), `
		INSERT INTO expenses (user_id, title, amount_minor, category_id, expense_date, currency, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+expenseColumns, user.id, input.Title, amount, *input.CategoryID, date, currency, input.Note)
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

func (api expenseAPI) update(w http.ResponseWriter, r *http.Request, user ledgerUser) {
	id, ok := expensePathID(w, r)
	if !ok {
		return
	}
	input, date := decodeExpenseMutation(w, r)
	if input == nil {
		return
	}
	ctx := r.Context()
	var currency string
	err := api.pool.QueryRow(ctx, `SELECT currency FROM expenses WHERE id = $1 AND user_id = $2`, id, user.id).Scan(&currency)
	if errors.Is(err, pgx.ErrNoRows) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		apiFailure(w, "read expense currency", err)
		return
	}
	amount, ok := input.amountMinor(w, currency)
	if !ok {
		return
	}
	rows, err := api.pool.Query(ctx, `
		UPDATE expenses SET title = $3, amount_minor = $4, category_id = $5, expense_date = $6, note = $7
		WHERE id = $1 AND user_id = $2
		RETURNING `+expenseColumns, id, user.id, input.Title, amount, *input.CategoryID, date, input.Note)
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

func (api expenseAPI) delete(w http.ResponseWriter, r *http.Request, user ledgerUser) {
	id, ok := expensePathID(w, r)
	if !ok {
		return
	}
	result, err := api.pool.Exec(r.Context(), `DELETE FROM expenses WHERE id = $1 AND user_id = $2`, id, user.id)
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
