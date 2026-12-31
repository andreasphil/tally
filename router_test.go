package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	testUsername = "tally"
	testPassword = "correct horse"
)

type testApp struct {
	t       *testing.T
	store   *store
	handler http.Handler
	session *http.Cookie
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()

	app := &testApp{t: t, store: newTestStore(t, time.UTC)}
	app.setPassword(testPassword)

	return app
}

func newLoggedInTestApp(t *testing.T) *testApp {
	t.Helper()

	app := newTestApp(t)
	app.login()

	return app
}

func (a *testApp) setPassword(password string) {
	a.t.Helper()

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		a.t.Fatal(err)
	}
	auth, err := newAuth(a.store, testUsername, string(hash), true)
	if err != nil {
		a.t.Fatal(err)
	}

	a.handler = newRouter(a.store, auth)
}

func (a *testApp) login() {
	a.t.Helper()

	res := a.post("/login", url.Values{"username": {testUsername}, "password": {testPassword}})
	assertRedirect(a.t, res, "/counters/")
	if a.session == nil {
		a.t.Fatal("login did not set a session cookie")
	}
}

func (a *testApp) get(path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("Sec-Fetch-Mode", "navigate")

	return a.do(req)
}

func (a *testApp) post(path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Sec-Fetch-Site", "same-origin")

	return a.do(req)
}

func (a *testApp) delete(path string) *httptest.ResponseRecorder {
	return a.do(httptest.NewRequest("DELETE", path, nil))
}

func (a *testApp) do(req *http.Request) *httptest.ResponseRecorder {
	if a.session != nil {
		req.AddCookie(a.session)
	}

	res := httptest.NewRecorder()
	a.handler.ServeHTTP(res, req)

	if cookie := findSessionCookie(res); cookie != nil {
		a.session = cookie
		if cookie.MaxAge < 0 {
			a.session = nil
		}
	}

	return res
}

func findSessionCookie(res *httptest.ResponseRecorder) *http.Cookie {
	for _, cookie := range res.Result().Cookies() {
		if cookie.Name == sessionCookie {
			return cookie
		}
	}

	return nil
}

func assertStatus(t *testing.T, res *httptest.ResponseRecorder, want int) {
	t.Helper()

	if res.Code != want {
		t.Fatalf("got status %d, want %d", res.Code, want)
	}
}

func assertRedirect(t *testing.T, res *httptest.ResponseRecorder, want string) {
	t.Helper()

	assertStatus(t, res, http.StatusSeeOther)
	if got := res.Header().Get("Location"); got != want {
		t.Fatalf("got redirect to %q, want %q", got, want)
	}
}

func assertView(t *testing.T, res *httptest.ResponseRecorder, want ...string) {
	t.Helper()

	assertStatus(t, res, http.StatusOK)
	for _, s := range want {
		if !strings.Contains(res.Body.String(), s) {
			t.Errorf("view does not contain %q", s)
		}
	}
}

func TestLanding(t *testing.T) {
	app := newTestApp(t)
	createTestCounter(t, app.store, "Coffee", 1)
	assertView(t, app.get("/"), "Get started")

	app.login()
	assertRedirect(t, app.get("/"), "/counters/")
}

func TestLandingWithoutCounters(t *testing.T) {
	app := newLoggedInTestApp(t)
	assertView(t, app.get("/"), "Get started")
}

func TestLogin(t *testing.T) {
	app := newTestApp(t)
	assertView(t, app.get("/login"), `name="username"`, `name="password"`)

	app.login()

	c := app.session
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Errorf("session cookie has unsafe attributes: %v", c)
	}

	assertView(t, app.get("/counters/"))
	assertRedirect(t, app.get("/login"), "/counters/")
}

func TestLoginWithWrongCredentials(t *testing.T) {
	tests := []struct {
		name string
		form url.Values
	}{
		{"wrong password", url.Values{"username": {testUsername}, "password": {"wrong"}}},
		{"wrong username", url.Values{"username": {"wrong"}, "password": {testPassword}}},
		{"empty form", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newTestApp(t)

			res := app.post("/login", tt.form)
			assertRedirect(t, res, "/login?failed=1")
			if app.session != nil {
				t.Error("failed login set a session cookie")
			}

			assertView(t, app.get("/login?failed=1"), "Wrong username or password.")
		})
	}
}

func TestLogout(t *testing.T) {
	app := newLoggedInTestApp(t)
	session := app.session

	assertRedirect(t, app.post("/logout", nil), "/login")
	if app.session != nil {
		t.Error("logout did not clear the session cookie")
	}

	app.session = session
	assertRedirect(t, app.get("/counters/"), "/login")
}

func TestPasswordChangeEndsSession(t *testing.T) {
	app := newLoggedInTestApp(t)
	app.setPassword("something else")
	assertRedirect(t, app.get("/counters/"), "/login")
}

func TestSessionLifetime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := newLoggedInTestApp(t)

		time.Sleep(time.Hour)
		if findSessionCookie(app.get("/counters/")) != nil {
			t.Error("fresh session was renewed")
		}

		time.Sleep(sessionLifetime - 2*time.Hour)
		if findSessionCookie(app.get("/counters/")) == nil {
			t.Error("old session was not renewed")
		}

		time.Sleep(sessionLifetime - time.Hour)
		assertView(t, app.get("/counters/"))

		time.Sleep(sessionLifetime)
		assertRedirect(t, app.get("/counters/"), "/login")
	})
}

func TestCountersRequireLogin(t *testing.T) {
	app := newTestApp(t)
	id := createTestCounter(t, app.store, "Coffee", 3)
	path := "/counters/" + id + "/"

	tests := []struct{ method, path string }{
		{"GET", "/counters/"},
		{"POST", "/counters/"},
		{"GET", path},
		{"POST", path},
		{"DELETE", path},
		{"GET", "/unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			assertStatus(t, app.do(req), http.StatusUnauthorized)

			req = httptest.NewRequest(tt.method, tt.path, nil)
			req.Header.Set("Sec-Fetch-Mode", "navigate")
			assertRedirect(t, app.do(req), "/login")
		})
	}

	counters, err := app.store.GetCounters(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(counters) != 1 || counters[0] != (Counter{id, "Coffee", 3}) {
		t.Errorf("counters changed without login: %+v", counters)
	}
}

func TestCrossOriginRequestsAreRejected(t *testing.T) {
	app := newLoggedInTestApp(t)
	id := createTestCounter(t, app.store, "Coffee", 3)

	req := httptest.NewRequest("DELETE", "/counters/"+id+"/", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")

	assertStatus(t, app.do(req), http.StatusForbidden)
	assertCounter(t, app.store, Counter{id, "Coffee", 3})
}

func TestGetCountersView(t *testing.T) {
	app := newLoggedInTestApp(t)
	coffee := createTestCounter(t, app.store, "Coffee", 1234)
	unnamed := createTestCounter(t, app.store, "", 0)

	res := app.get("/counters/")
	assertView(t, res,
		"<title>Counters - Tally</title>",
		`href="/counters/`+coffee+`/"`, "Coffee", "1234",
		`href="/counters/`+unnamed+`/"`, "Unnamed",
	)

	if got := res.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("got Cache-Control %q, want no-store", got)
	}
}

func TestGetCounterView(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := newLoggedInTestApp(t)
		id := createTestCounter(t, app.store, "Coffee", 3)

		assertView(t, app.get("/counters/"+id+"/"),
			"<title>Coffee - Tally</title>",
			`name="original_count" value="3"`,
			"01.01.2000",
			"1 Jan",
			"<span>Sat</span>",
			"&#43;3",
			`<li data-delta="3" class="tracked">`,
			`<li data-delta="0" >`,
		)
	})
}

func TestGetCounterViewShowsYearOfOlderUpdates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := newTestApp(t)
		id := createTestCounter(t, app.store, "Coffee", 3)
		time.Sleep(366 * 24 * time.Hour)
		updateTestCounter(t, app.store, id, "Coffee", -1)
		app.login()

		res := app.get("/counters/" + id + "/")
		assertView(t, res, "1 Jan 2000", `value="-1" class="negative"`)
		if strings.Contains(res.Body.String(), "1 Jan 2001") {
			t.Error("view shows the current year in the history")
		}
	})
}

func TestLastSevenDays(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2027, 1, 1, 23, 30, 0, 0, time.UTC).In(berlin)
	updates := []CounterUpdate{
		{day(2027, 1, 2), 1},
		{day(2026, 12, 31), -2},
		{day(2026, 12, 27), 3},
		{day(2026, 12, 26), 4},
	}

	want := []CounterUpdate{
		{day(2026, 12, 27), 3},
		{day(2026, 12, 28), 0},
		{day(2026, 12, 29), 0},
		{day(2026, 12, 30), 0},
		{day(2026, 12, 31), -2},
		{day(2027, 1, 1), 0},
		{day(2027, 1, 2), 1},
	}

	if got := lastSevenDays(updates, now); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestGetCounterViewWithoutNameAndHistory(t *testing.T) {
	app := newLoggedInTestApp(t)
	id := createTestCounter(t, app.store, "", 0)

	assertView(t, app.get("/counters/"+id+"/"), "<title>Unnamed - Tally</title>", "No changes yet.")
}

func TestCounterNamesAreEscaped(t *testing.T) {
	app := newLoggedInTestApp(t)
	name := `"><script>alert(1)</script>`
	id := createTestCounter(t, app.store, name, 0)

	for _, path := range []string{"/counters/", "/counters/" + id + "/"} {
		res := app.get(path)
		assertView(t, res, "&lt;script&gt;")
		if strings.Contains(res.Body.String(), name) {
			t.Errorf("%s contains the unescaped name", path)
		}
	}
}

func TestPostCounters(t *testing.T) {
	app := newLoggedInTestApp(t)
	res := app.post("/counters/", nil)

	counters, err := app.store.GetCounters(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(counters) != 1 {
		t.Fatalf("got %d counters, want 1", len(counters))
	}

	path := "/counters/" + counters[0].ID + "/"
	assertRedirect(t, res, path)
	assertView(t, app.get(path))
}

func TestPostCounter(t *testing.T) {
	tests := []struct {
		name            string
		original, count string
		want            int64
	}{
		{"increment", "10", "11", 11},
		{"decrement", "10", "8", 8},
		{"negative", "10", "-5", -5},
		{"unchanged", "10", "10", 10},
		{"upper limit", "10", "1000000000", 1_000_000_000},
		{"lower limit", "10", "-1000000000", -1_000_000_000},
		{"outdated form", "7", "8", 11},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newLoggedInTestApp(t)
			id := createTestCounter(t, app.store, "Before", 10)

			res := app.post("/counters/"+id+"/", url.Values{
				"name":           {"  After "},
				"original_count": {tt.original},
				"count":          {tt.count},
			})

			assertRedirect(t, res, "/counters/")
			assertCounter(t, app.store, Counter{id, "After", tt.want})
		})
	}
}

func TestPostCounterWithInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		form url.Values
	}{
		{"empty form", nil},
		{"missing original", url.Values{"count": {"1"}}},
		{"missing count", url.Values{"original_count": {"3"}}},
		{"not a number", url.Values{"original_count": {"3"}, "count": {"many"}}},
		{"decimal", url.Values{"original_count": {"3"}, "count": {"1.5"}}},
		{"above limit", url.Values{"original_count": {"3"}, "count": {"1000000001"}}},
		{"below limit", url.Values{"original_count": {"3"}, "count": {"-1000000001"}}},
		{"body too large", url.Values{
			"original_count": {"3"},
			"count":          {"4"},
			"name":           {strings.Repeat("a", maxBodyBytes)},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newLoggedInTestApp(t)
			id := createTestCounter(t, app.store, "Coffee", 3)

			assertStatus(t, app.post("/counters/"+id+"/", tt.form), http.StatusBadRequest)
			assertCounter(t, app.store, Counter{id, "Coffee", 3})
		})
	}
}

func TestDeleteCounterRequest(t *testing.T) {
	app := newLoggedInTestApp(t)
	id := createTestCounter(t, app.store, "Coffee", 3)
	path := "/counters/" + id + "/"

	assertStatus(t, app.delete(path), http.StatusNoContent)
	assertStatus(t, app.get(path), http.StatusNotFound)
}

func TestNotFound(t *testing.T) {
	app := newLoggedInTestApp(t)
	form := url.Values{"original_count": {"0"}, "count": {"1"}}

	assertStatus(t, app.get("/counters/missing/"), http.StatusNotFound)
	assertStatus(t, app.post("/counters/missing/", form), http.StatusNotFound)
	assertStatus(t, app.delete("/counters/missing/"), http.StatusNotFound)
	assertStatus(t, app.get("/unknown"), http.StatusNotFound)
}
