//go:build integration

package integration

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	categoriesPath = "/api/categories"
	expensesPath   = "/api/expenses"
	dashboardPath  = expensesPath + "/dashboard"
)

func TestBrowserExpenses(t *testing.T) {
	baseURL := strings.TrimRight(os.Getenv("EXPTRACK_TEST_URL"), "/")
	if baseURL == "" {
		t.Fatal("set EXPTRACK_TEST_URL to run against a Go preview")
	}
	api := authClient{baseURL: baseURL}
	t.Run("health", func(t *testing.T) {
		api.send(t, newHTTPClient(), http.MethodGet, "/healthz", http.StatusNoContent, request{})
	})

	t.Run("anonymous create with valid CSRF", func(t *testing.T) {
		browser := newBrowser(t)
		token, _ := api.csrf(t, browser)
		draft := ledgerDraft{Title: "Coffee", Amount: "1.00", CategoryID: 1, Date: "2024-01-15", Currency: "USD"}
		api.send(t, browser, http.MethodPost, expensesPath, http.StatusUnauthorized, draft.request(t, token))
	})

	suffix := strings.ToLower(rand.Text()) + "@example.com"
	ownerEmail, otherEmail := "ledger-owner-"+suffix, "ledger-other-"+suffix
	db := expenseTestDB(t, ownerEmail, otherEmail)
	owner := signIntoLedger(t, api, ownerEmail, "JPY")
	other := signIntoLedger(t, api, otherEmail, "USD")

	t.Run("browser requests stay bound to the displayed account", func(t *testing.T) {
		stale := request{account: ownerEmail}
		api.send(t, other.client, http.MethodGet, expensesPath, http.StatusUnauthorized, stale)
		if got := api.send(t, other.client, http.MethodGet, csrfPath, http.StatusUnauthorized, stale); len(got.cookies) != 0 {
			t.Fatal("stale CSRF request changed the browser cookie")
		}
		draft := ledgerDraft{Title: "Stale draft", Amount: "12.34", CategoryID: 1, Date: "2026-01-15"}
		stale = draft.request(t, other.csrf)
		stale.account = ownerEmail
		api.send(t, other.client, http.MethodPost, expensesPath, http.StatusUnauthorized, stale)
		api.send(t, other.client, http.MethodPost, logoutPath, http.StatusUnauthorized, stale)
		api.getSession(t, other.client, nil, http.StatusOK).check(t, otherEmail, "USD")
		other.history(t, nil).check(t, nil, false)
		api.send(t, owner.client, http.MethodGet, expensesPath, http.StatusOK, request{account: ownerEmail})
	})

	t.Run("protected categories", func(t *testing.T) {
		anonymous := newHTTPClient()
		for _, path := range []string{categoriesPath, expensesPath, dashboardPath} {
			api.send(t, anonymous, http.MethodGet, path, http.StatusUnauthorized, request{})
		}
		catalog := expenseJSON[[]struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		}](t, owner.get(t, categoriesPath))
		names := []string{"Dining", "Education", "Entertainment", "Fuel", "Gifts & Donations", "Groceries", "Healthcare", "Housing", "Insurance", "Other", "Personal Care", "Shopping", "Subscriptions", "Transportation", "Travel", "Utilities"}
		if len(catalog) != len(names) {
			t.Fatalf("got %d categories, want %d", len(catalog), len(names))
		}
		for i, name := range names {
			if catalog[i].ID != i+1 || catalog[i].Name != name {
				t.Errorf("category at index %d = %+v, want (%d, %q)", i, catalog[i], i+1, name)
			}
		}
	})

	empty := expenseJSON[ledgerDashboard](t, owner.get(t, dashboardPath))
	if empty.Currencies == nil || len(empty.Currencies) != 0 || empty.RecentExpenses == nil || len(empty.RecentExpenses) != 0 {
		t.Fatalf("new user's dashboard must have two empty JSON arrays: %+v", empty)
	}
	month, err := time.Parse("2006-01", empty.Month)
	if err != nil {
		t.Fatalf("invalid dashboard month %q: %v", empty.Month, err)
	}
	oldDate := month.AddDate(0, 0, -1).Format(time.DateOnly)

	t.Run("history, currencies and owner-scoped mutations", func(t *testing.T) {
		jpyDraft := ledgerDraft{Title: "  Arctic Coffee beans  ", Amount: "123", CategoryID: 6, Date: oldDate}
		for _, token := range []string{"", other.csrf} {
			api.send(t, owner.client, http.MethodPost, expensesPath, http.StatusForbidden, jpyDraft.request(t, token))
		}
		owner.history(t, nil).check(t, nil, false)
		jpy := owner.create(t, jpyDraft)
		jpy.check(t, "Arctic Coffee beans", "123", 6, oldDate, "JPY", 0, "null")

		// A signed-in browser should use the account's current default, not the
		// default at login. Edits must still use the original expense currency.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := db.Exec(ctx, "UPDATE users SET default_currency = 'USD' WHERE email = $1", ownerEmail); err != nil {
			t.Fatalf("change account default currency: %v", err)
		}
		bhdDraft := ledgerDraft{Title: "Books", Amount: "1.234", CategoryID: 2, Date: oldDate, Currency: "BHD", Note: "  Arctic, coffee by Marina  "}
		bhd := owner.create(t, bhdDraft)
		bhd.check(t, "Books", "1234", 2, oldDate, "BHD", 3, `"Arctic, coffee by Marina"`)
		usd := owner.create(t, ledgerDraft{Title: "Arctic ground coffee", Amount: "4.50", CategoryID: 6, Date: oldDate})
		usd.check(t, "Arctic ground coffee", "450", 6, oldDate, "USD", 2, "null")
		olderDraft := bhdDraft
		olderDraft.Title = "Notes on __exptrack_no_match__"
		olderDraft.Date = month.AddDate(0, 0, -2).Format(time.DateOnly)
		older := owner.create(t, olderDraft)
		otherExpense := other.create(t, bhdDraft)

		filters := url.Values{"from": {oldDate}, "to": {oldDate}, "limit": {"2"}}
		cursor := owner.history(t, filters).check(t, []int{usd.ID, bhd.ID}, true)
		filters.Set("cursor", cursor)
		owner.history(t, filters).check(t, []int{jpy.ID}, false)
		owner.history(t, nil).check(t, []int{usd.ID, bhd.ID, jpy.ID, older.ID}, false)
		other.history(t, nil).check(t, []int{otherExpense.ID}, false)
		owner.history(t, url.Values{"query": {"ARCTIC, coffee!"}, "categoryId": {"2"}, "currency": {"BHD"}, "from": {oldDate}}).check(t, []int{bhd.ID}, false)
		owner.history(t, url.Values{"query": {"Arctic coffee"}}).check(t, []int{bhd.ID, jpy.ID, older.ID}, false)
		owner.history(t, url.Values{"query": {"\t\u2003\n"}}).check(t, []int{usd.ID, bhd.ID, jpy.ID, older.ID}, false)
		owner.history(t, url.Values{"query": {` -! " _ `}}).check(t, nil, false)
		owner.history(t, url.Values{"query": {` -"Arctic" coffee! `}}).check(t, []int{bhd.ID, jpy.ID, older.ID}, false)
		owner.history(t, url.Values{"query": {strings.Repeat("𐐀", 250)}}).check(t, nil, false)
		owner.history(t, url.Values{"currency": {"USD"}}).check(t, []int{usd.ID}, false)
		owner.history(t, url.Values{"categoryId": {"6"}}).check(t, []int{usd.ID, jpy.ID}, false)

		path := expensesPath + "/" + strconv.Itoa(jpy.ID)
		updatedDraft := ledgerDraft{Title: "Bus pass", Amount: "250", CategoryID: 14, Date: oldDate, Currency: "BHD", Note: "  "}
		api.send(t, other.client, http.MethodPut, path, http.StatusNotFound, updatedDraft.request(t, other.csrf))
		api.send(t, other.client, http.MethodDelete, path, http.StatusNotFound, request{csrf: other.csrf})
		api.send(t, owner.client, http.MethodPut, path, http.StatusForbidden, updatedDraft.request(t, other.csrf))
		api.send(t, owner.client, http.MethodDelete, path, http.StatusForbidden, request{})
		owner.history(t, url.Values{"query": {"beans"}}).check(t, []int{jpy.ID}, false)
		updated := expenseJSON[ledgerExpense](t, owner.send(t, http.MethodPut, path, http.StatusOK, updatedDraft.request(t, owner.csrf)))
		if updated.ID != jpy.ID {
			t.Errorf("update returned expense ID %d, want %d", updated.ID, jpy.ID)
		}
		updated.check(t, "Bus pass", "250", 14, oldDate, "JPY", 0, "null")
		owner.history(t, url.Values{"query": {"Bus pass"}}).check(t, []int{jpy.ID}, false)
		owner.history(t, url.Values{"query": {"beans"}}).check(t, nil, false)
		if res := owner.send(t, http.MethodDelete, path, http.StatusNoContent, request{csrf: owner.csrf}); len(res.body) != 0 {
			t.Errorf("delete returned a body: %q", res.body)
		}
		owner.send(t, http.MethodDelete, path, http.StatusNotFound, request{csrf: owner.csrf})
		owner.history(t, nil).check(t, []int{usd.ID, bhd.ID, older.ID}, false)
		other.history(t, nil).check(t, []int{otherExpense.ID}, false)
	})

	t.Run("invalid input", func(t *testing.T) {
		cursor := func(payload string) string {
			return base64.RawURLEncoding.EncodeToString([]byte(payload))
		}
		for _, query := range []string{
			"limit=0", "limit=51", "limit=1.5", "categoryId=99", "categoryId=4294967297",
			"currency=", "currency=ZZZ", "currency=usd", "currency=XAU", "from=2025-02-29", "from=2026-08-31&to=2026-08-01",
			"cursor=", "cursor=ab%2B%2F", "cursor=" + strings.Repeat("a", 65),
			"cursor=" + cursor("2025-02-29|1"), "cursor=" + cursor(oldDate+"|0"),
			"cursor=" + cursor(oldDate+"|2147483648"), "cursor=" + cursor(oldDate+"|1|2"),
			"cursor=%0A" + cursor(oldDate+"|1"), "cursor=" + cursor(oldDate+"|12") + "%3D%3D",
			"query=" + url.QueryEscape(strings.Repeat("𐐀", 251)),
		} {
			owner.send(t, http.MethodGet, expensesPath+"?"+query, http.StatusBadRequest, request{})
		}
		body := ledgerDraft{Title: "Invalid", Amount: "1.1", CategoryID: 1, Date: oldDate, Currency: "JPY"}
		owner.send(t, http.MethodPost, expensesPath, http.StatusBadRequest, body.request(t, owner.csrf))
		body.Amount, body.Currency = "92233720368547758.08", "USD"
		owner.send(t, http.MethodPost, expensesPath, http.StatusBadRequest, body.request(t, owner.csrf))
		body.Amount, body.CategoryID = "1.00", 99
		owner.send(t, http.MethodPost, expensesPath, http.StatusBadRequest, body.request(t, owner.csrf))
		body.Title, body.CategoryID = "\u2003", 1
		owner.send(t, http.MethodPost, expensesPath, http.StatusBadRequest, body.request(t, owner.csrf)).
			checkDetail(t, "Title is required")
		body.Title = "Invalid"
		for _, code := range []string{"ZZZ", "XAU"} {
			body.Currency = code
			res := owner.send(t, http.MethodPost, expensesPath, http.StatusBadRequest, body.request(t, owner.csrf))
			if detail := expenseJSON[struct{ Detail string }](t, res).Detail; detail != "Currency is invalid" {
				t.Errorf("invalid currency detail for %s = %q", code, detail)
			}
		}
		body.Title, body.Currency = strings.Repeat("𐐀", 61), "USD"
		owner.send(t, http.MethodPost, expensesPath, http.StatusBadRequest, body.request(t, owner.csrf)).
			checkDetail(t, "Title is too long")
		body.Title, body.Note = "Invalid", strings.Repeat("𐐀", 251)
		owner.send(t, http.MethodPost, expensesPath, http.StatusBadRequest, body.request(t, owner.csrf)).
			checkDetail(t, "Note is too long")
		body.Note, body.Date = "", "2025-02-29"
		owner.send(t, http.MethodPost, expensesPath, http.StatusBadRequest, body.request(t, owner.csrf)).
			checkDetail(t, "Date is invalid")
		owner.send(t, http.MethodPost, expensesPath, http.StatusBadRequest, request{contentType: "application/json", body: `{"title":`, csrf: owner.csrf})
		owner.send(t, http.MethodDelete, expensesPath+"/not-an-id", http.StatusBadRequest, request{csrf: owner.csrf})
		owner.history(t, url.Values{"query": {"Invalid"}}).check(t, nil, false)
	})

	t.Run("required fields and positive amount", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			fields string
			detail string
		}{
			{"missing category", `"date":"2024-01-15","amount":"1.00"`, "Category is invalid"},
			{"null category", `"categoryId":null,"date":"2024-01-15","amount":"1.00"`, "Category is invalid"},
			{"empty category", `"categoryId":"","date":"2024-01-15","amount":"1.00"`, "Request body is invalid"},
			{"missing date", `"categoryId":1,"amount":"1.00"`, "Date is invalid"},
			{"empty date", `"categoryId":1,"date":"","amount":"1.00"`, "Date is invalid"},
			{"missing amount", `"categoryId":1,"date":"2024-01-15"`, "Amount is required"},
			{"empty amount", `"categoryId":1,"date":"2024-01-15","amount":""`, "Amount is required"},
			{"zero amount", `"categoryId":1,"date":"2024-01-15","amount":"0.00"`, "Amount is invalid"},
			{"negative amount", `"categoryId":1,"date":"2024-01-15","amount":"-1.00"`, "Amount is invalid"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				input := request{
					contentType: "application/json",
					body:        `{"title":"Invalid","currency":"USD",` + tc.fields + `}`,
					csrf:        owner.csrf,
				}
				owner.send(t, http.MethodPost, expensesPath, http.StatusBadRequest, input).checkDetail(t, tc.detail)
			})
		}
		owner.history(t, url.Values{"query": {"Invalid"}}).check(t, nil, false)
	})

	t.Run("NUL in expense text is rejected", func(t *testing.T) {
		draft := ledgerDraft{Title: "Coffee\u0000", Amount: "1.00", CategoryID: 1, Date: oldDate, Currency: "USD"}
		owner.send(t, http.MethodPost, expensesPath, http.StatusBadRequest, draft.request(t, owner.csrf)).
			checkDetail(t, "Title contains a NUL character")

		draft.Title = "Coffee"
		item := owner.create(t, draft)
		path := expensesPath + "/" + strconv.Itoa(item.ID)
		t.Cleanup(func() {
			owner.send(t, http.MethodDelete, path, http.StatusNoContent, request{csrf: owner.csrf})
		})
		draft.Note = "note\u0000"
		owner.send(t, http.MethodPut, path, http.StatusBadRequest, draft.request(t, owner.csrf)).
			checkDetail(t, "Note contains a NUL character")
		owner.history(t, url.Values{"query": {"Coffee"}, "currency": {"USD"}, "categoryId": {"1"}}).
			check(t, []int{item.ID}, false)
	})

	t.Run("IRR scale and leap day survive replayed edits", func(t *testing.T) {
		const date = "2024-02-29"
		draft := ledgerDraft{Title: strings.Repeat("𐐀", 60), Amount: "12.34", CategoryID: 1, Date: date, Currency: "IRR"}
		item := owner.create(t, draft)
		item.check(t, draft.Title, "1234", 1, date, "IRR", 2, "null")
		path := expensesPath + "/" + strconv.Itoa(item.ID)
		// The edit form reconstructs 12.34 from 1234 using the returned scale.
		// Neither an omitted code nor a stale code in a replay can rescale it.
		draft.Title = "Edited archive"
		for _, code := range []string{"", "JPY", "JPY"} {
			draft.Currency = code
			updated := expenseJSON[ledgerExpense](t, owner.send(t, http.MethodPut, path, http.StatusOK, draft.request(t, owner.csrf)))
			updated.check(t, draft.Title, "1234", 1, date, "IRR", 2, "null")
		}
		page := owner.history(t, url.Values{"from": {date}, "to": {date}, "currency": {"IRR"}})
		page.check(t, []int{item.ID}, false)
		if len(page.Items) == 1 {
			page.Items[0].check(t, draft.Title, "1234", 1, date, "IRR", 2, "null")
		}
		owner.send(t, http.MethodDelete, path, http.StatusNoContent, request{csrf: owner.csrf})
	})

	t.Run("dashboard totals and ordering", func(t *testing.T) {
		firstDay, secondDay := month.Format(time.DateOnly), month.AddDate(0, 0, 1).Format(time.DateOnly)
		create := func(browser ledgerBrowser, amount string, category int, date, currency string) int {
			t.Helper()
			return browser.create(t, ledgerDraft{Title: "Dashboard item", Amount: amount, CategoryID: category, Date: date, Currency: currency}).ID
		}
		create(owner, "4.50", 1, secondDay, "USD")
		bhdA := create(owner, "9223372036854775.807", 6, secondDay, "BHD")
		bhdB := create(owner, "0.100", 2, secondDay, "BHD")
		bhdC := create(owner, "0.100", 1, secondDay, "BHD")
		bhdD := create(owner, "9223372036854775.807", 6, secondDay, "BHD")
		create(owner, "123", 14, firstDay, "JPY")
		create(owner, "12.34", 3, firstDay, "IRR")
		create(owner, "10.00", 1, oldDate, "USD")
		future := create(owner, "20.00", 1, month.AddDate(0, 1, 0).Format(time.DateOnly), "USD")
		create(other, "99.99", 1, secondDay, "USD")

		got := expenseJSON[ledgerDashboard](t, owner.get(t, dashboardPath))
		zero, two, three := 0, 2, 3
		want := []ledgerCurrency{
			{Currency: "BHD", FractionDigits: &three, TotalMinor: "18446744073709551814", Categories: []ledgerCategoryTotal{{6, "18446744073709551614"}, {1, "100"}, {2, "100"}}},
			{Currency: "IRR", FractionDigits: &two, TotalMinor: "1234", Categories: []ledgerCategoryTotal{{3, "1234"}}},
			{Currency: "JPY", FractionDigits: &zero, TotalMinor: "123", Categories: []ledgerCategoryTotal{{14, "123"}}},
			{Currency: "USD", FractionDigits: &two, TotalMinor: "450", Categories: []ledgerCategoryTotal{{1, "450"}}},
		}
		if got.Month != empty.Month || !reflect.DeepEqual(got.Currencies, want) {
			t.Errorf("dashboard totals for %q = %+v, want %q with %+v", got.Month, got.Currencies, empty.Month, want)
		}
		wantRecent := []int{future, bhdD, bhdC, bhdB, bhdA}
		if !sameExpenseIDs(got.RecentExpenses, wantRecent) {
			t.Errorf("dashboard recent expenses = %+v, want IDs %v", got.RecentExpenses, wantRecent)
		}
	})
}

func expenseTestDB(t *testing.T, ownerEmail, otherEmail string) *pgx.Conn {
	t.Helper()
	dsn := os.Getenv("EXPTRACK_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("EXPTRACK_TEST_DATABASE_URL must point to the preview's disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect to integration database: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		defer db.Close(ctx)
		if _, err := db.Exec(ctx, `DELETE FROM expenses WHERE user_id IN (SELECT id FROM users WHERE email IN ($1, $2))`, ownerEmail, otherEmail); err != nil {
			t.Errorf("clean up integration expenses: %v", err)
			return
		}
		if _, err := db.Exec(ctx, "DELETE FROM users WHERE email IN ($1, $2)", ownerEmail, otherEmail); err != nil {
			t.Errorf("clean up integration users: %v", err)
		}
	})
	return db
}

type ledgerBrowser struct {
	api    authClient
	client *http.Client
	csrf   string
}

func signIntoLedger(t *testing.T, api authClient, email, currency string) ledgerBrowser {
	t.Helper()
	client := newBrowser(t)
	token, _ := api.csrf(t, client)
	const password = "Disposable expense integration password"
	api.register(t, client, token, email, password, currency, http.StatusCreated)
	api.login(t, client, nil, token, email, password, http.StatusNoContent)
	token, _ = api.csrf(t, client)
	return ledgerBrowser{api: api, client: client, csrf: token}
}

func (b ledgerBrowser) send(t *testing.T, method, path string, status int, input request) response {
	t.Helper()
	return b.api.send(t, b.client, method, path, status, input)
}

func (b ledgerBrowser) get(t *testing.T, path string) response {
	t.Helper()
	return b.send(t, http.MethodGet, path, http.StatusOK, request{})
}

func (b ledgerBrowser) create(t *testing.T, draft ledgerDraft) ledgerExpense {
	t.Helper()
	return expenseJSON[ledgerExpense](t, b.send(t, http.MethodPost, expensesPath, http.StatusCreated, draft.request(t, b.csrf)))
}

func (b ledgerBrowser) history(t *testing.T, filters url.Values) ledgerPage {
	t.Helper()
	path := expensesPath
	if len(filters) != 0 {
		path += "?" + filters.Encode()
	}
	return expenseJSON[ledgerPage](t, b.get(t, path))
}

func expenseJSON[T any](t *testing.T, res response) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(res.body, &value); err != nil {
		t.Fatalf("decode JSON %q: %v", res.body, err)
	}
	return value
}

type ledgerDraft struct {
	Title      string `json:"title"`
	Amount     string `json:"amount"`
	CategoryID int    `json:"categoryId"`
	Date       string `json:"date"`
	Currency   string `json:"currency,omitempty"`
	Note       string `json:"note,omitempty"`
}

func (d ledgerDraft) request(t *testing.T, csrf string) request {
	t.Helper()
	body, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return request{contentType: "application/json", body: string(body), csrf: csrf}
}

type ledgerExpense struct {
	ID             int             `json:"id"`
	Title          string          `json:"title"`
	AmountMinor    string          `json:"amountMinor"`
	CategoryID     int             `json:"categoryId"`
	Date           string          `json:"date"`
	Currency       string          `json:"currency"`
	FractionDigits *int            `json:"fractionDigits"`
	Note           json.RawMessage `json:"note"`
}

func (e ledgerExpense) check(t *testing.T, title, minor string, category int, date, currency string, fractionDigits int, noteJSON string) {
	t.Helper()
	if e.ID <= 0 || e.Title != title || e.AmountMinor != minor || e.CategoryID != category || e.Date != date || e.Currency != currency || string(e.Note) != noteJSON {
		t.Errorf("expense = (%d, %q, %q, %d, %q, %q, %s), want (positive ID, %q, %q, %d, %q, %q, %s)",
			e.ID, e.Title, e.AmountMinor, e.CategoryID, e.Date, e.Currency, e.Note, title, minor, category, date, currency, noteJSON)
	}
	if e.FractionDigits == nil {
		t.Errorf("expense %d omitted fractionDigits", e.ID)
	} else if *e.FractionDigits != fractionDigits {
		t.Errorf("expense %d fractionDigits = %d, want %d", e.ID, *e.FractionDigits, fractionDigits)
	}
}

type ledgerPage struct {
	Items      []ledgerExpense `json:"items"`
	NextCursor json.RawMessage `json:"nextCursor"`
}

func (p ledgerPage) check(t *testing.T, want []int, hasMore bool) string {
	t.Helper()
	if p.Items == nil || !sameExpenseIDs(p.Items, want) {
		t.Errorf("history items = %+v, want JSON array with IDs %v", p.Items, want)
	}
	if !hasMore {
		if string(p.NextCursor) != "null" {
			t.Errorf("history nextCursor = %q, want JSON null", p.NextCursor)
		}
		return ""
	}
	var cursor string
	if err := json.Unmarshal(p.NextCursor, &cursor); err != nil || cursor == "" {
		t.Fatalf("history nextCursor = %q, want a nonempty JSON string", p.NextCursor)
	}
	return cursor
}

func sameExpenseIDs(expenses []ledgerExpense, ids []int) bool {
	return slices.EqualFunc(expenses, ids, func(item ledgerExpense, id int) bool { return item.ID == id })
}

type ledgerDashboard struct {
	Month          string           `json:"month"`
	Currencies     []ledgerCurrency `json:"currencies"`
	RecentExpenses []ledgerExpense  `json:"recentExpenses"`
}

type ledgerCurrency struct {
	Currency       string                `json:"currency"`
	FractionDigits *int                  `json:"fractionDigits"`
	TotalMinor     string                `json:"totalMinor"`
	Categories     []ledgerCategoryTotal `json:"categories"`
}

type ledgerCategoryTotal struct {
	CategoryID  int    `json:"categoryId"`
	AmountMinor string `json:"amountMinor"`
}
