package app

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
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
		detail = invalidCurrencyDetail
	}
	if detail != "" {
		return time.Time{}, validationError{detail: detail}
	}
	date, err := time.Parse(time.DateOnly, strings.TrimSpace(input.Date))
	if err != nil {
		return time.Time{}, validationError{detail: "Date is invalid"}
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

func (input *expenseInput) values(date time.Time, currency string) (expenseValues, error) {
	amount, err := parseAmountMinor(input.Amount, currency)
	if err != nil {
		return expenseValues{}, err
	}
	return expenseValues{
		title: input.Title, amountMinor: amount, categoryID: *input.CategoryID,
		date: date, note: input.Note,
	}, nil
}

func expensePathID(w http.ResponseWriter, r *http.Request) (int32, bool) {
	value := r.PathValue("expenseId")
	id, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		inputFailure(w, validationError{detail: "Expense ID is invalid"})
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
		currency, err = api.accounts.defaultCurrency(ctx, userID)
		if err != nil {
			accountFailure(w, r, api.sessions, err)
			return
		}
	}
	values, err := input.values(date, currency)
	if err != nil {
		inputFailure(w, err)
		return
	}
	created, err := api.ledger.create(ctx, userID, values, currency)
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
	currency, err := api.ledger.recordedCurrency(ctx, userID, id)
	if errors.Is(err, errExpenseNotFound) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		apiFailure(w, "read expense currency", err)
		return
	}
	values, err := input.values(date, currency)
	if err != nil {
		inputFailure(w, err)
		return
	}
	updated, err := api.ledger.update(ctx, userID, id, values)
	if errors.Is(err, errExpenseNotFound) {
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
	err := api.ledger.delete(r.Context(), userID, id)
	if errors.Is(err, errExpenseNotFound) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		apiFailure(w, "delete expense", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
