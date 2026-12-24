package main

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const expenseColumns = "id, title, amount_minor, category_id, expense_date, currency, note"

type expenseAPI struct{ pool *pgxpool.Pool }

type ledgerUser struct {
	id       int64
	currency string
}

type expense struct {
	ID          int32   `json:"id"`
	Title       string  `json:"title"`
	AmountMinor int64   `json:"amountMinor,string"`
	CategoryID  int32   `json:"categoryId"`
	Date        string  `json:"date"`
	Currency    string  `json:"currency"`
	Note        *string `json:"note"`
}

func scanExpense(row pgx.CollectableRow) (expense, error) {
	var item expense
	var date time.Time
	if err := row.Scan(&item.ID, &item.Title, &item.AmountMinor, &item.CategoryID, &date, &item.Currency, &item.Note); err != nil {
		return item, err
	}
	item.Date = date.Format(time.DateOnly)
	return item, nil
}

type category struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

var categories = [...]category{
	{1, "Dining"}, {2, "Education"}, {3, "Entertainment"}, {4, "Fuel"},
	{5, "Gifts & Donations"}, {6, "Groceries"}, {7, "Healthcare"}, {8, "Housing"},
	{9, "Insurance"}, {10, "Other"}, {11, "Personal Care"}, {12, "Shopping"},
	{13, "Subscriptions"}, {14, "Transportation"}, {15, "Travel"}, {16, "Utilities"},
}

func validCategory(id int32) bool {
	return id > 0 && int(id) <= len(categories)
}

func (api expenseAPI) routes(mux *http.ServeMux, sessions *sessions) {
	mux.HandleFunc("GET /api/categories", api.withUser(sessions, false, func(w http.ResponseWriter, _ *http.Request, _ ledgerUser) {
		writeJSON(w, http.StatusOK, categories[:])
	}))
	mux.HandleFunc("GET /api/expenses", api.withUser(sessions, false, api.history))
	mux.HandleFunc("GET /api/expenses/dashboard", api.withUser(sessions, false, api.dashboard))
	mux.HandleFunc("POST /api/expenses", api.withUser(sessions, true, api.create))
	mux.HandleFunc("PUT /api/expenses/{expenseId}", api.withUser(sessions, true, api.update))
	mux.HandleFunc("DELETE /api/expenses/{expenseId}", api.withUser(sessions, true, api.delete))
}

func (api expenseAPI) withUser(sessions *sessions, csrf bool, next func(http.ResponseWriter, *http.Request, ledgerUser)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if csrf && !sessions.acceptsCSRF(r) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		user := ledgerUser{id: sessions.userID(r)}
		if user.id == 0 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		err := api.pool.QueryRow(r.Context(), `SELECT default_currency FROM users WHERE id = $1`, user.id).Scan(&user.currency)
		if errors.Is(err, pgx.ErrNoRows) {
			sessions.signOut(w, r)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if err != nil {
			apiFailure(w, "load ledger user", err)
			return
		}
		next(w, r, user)
	}
}
