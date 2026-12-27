package app

import "net/http"

type expenseAPI struct {
	ledger   ledgerStore
	accounts *accounts
	sessions *sessions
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

func (api expenseAPI) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/categories", api.sessions.requireUser(func(w http.ResponseWriter, _ *http.Request, _ int64) {
		writeJSON(w, http.StatusOK, categories[:])
	}))
	mux.HandleFunc("GET /api/expenses", api.sessions.requireUser(api.history))
	mux.HandleFunc("GET /api/expenses/dashboard", api.sessions.requireUser(api.dashboard))
	mux.HandleFunc("POST /api/expenses", api.sessions.requireCSRF(api.sessions.requireUser(api.create)))
	mux.HandleFunc("PUT /api/expenses/{expenseId}", api.sessions.requireCSRF(api.sessions.requireUser(api.update)))
	mux.HandleFunc("DELETE /api/expenses/{expenseId}", api.sessions.requireCSRF(api.sessions.requireUser(api.delete)))
}
