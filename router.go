package main

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	maxBodyBytes = 64 << 10
	maxCount     = 1_000_000_000
	minCount     = -maxCount
)

func newRouter(store *store, auth *auth) http.Handler {
	authenticated := http.NewServeMux()

	authenticated.HandleFunc("GET /counters/{$}", getCounters(store))
	authenticated.HandleFunc("POST /counters/{$}", postCounters(store))
	authenticated.HandleFunc("GET /counters/{id}/{$}", getCounter(store))
	authenticated.HandleFunc("POST /counters/{id}/{$}", postCounter(store))
	authenticated.HandleFunc("DELETE /counters/{id}/{$}", deleteCounter(store))

	router := http.NewServeMux()

	router.HandleFunc("GET /{$}", getLanding(store, auth))
	router.HandleFunc("GET /login", getLogin(auth))
	router.HandleFunc("POST /login", postLogin(auth))
	router.HandleFunc("POST /logout", postLogout(auth))
	router.Handle("GET /static/", http.FileServerFS(static))

	router.Handle("/", auth.require(authenticated))

	return http.MaxBytesHandler(http.NewCrossOriginProtection().Handler(router), maxBodyBytes)
}

// landing ------------------------------------------------

func getLanding(store *store, auth *auth) http.HandlerFunc {
	landingView := compileTemplate("get_landing.html")

	return func(w http.ResponseWriter, r *http.Request) {
		hasCounters, err := store.HasCounters(r.Context())
		if err != nil {
			sendServerError(w, r, err)
			return
		}

		loggedIn, err := auth.authenticate(w, r)
		if err != nil {
			sendServerError(w, r, err)
			return
		}

		if hasCounters && loggedIn {
			http.Redirect(w, r, "/counters/", http.StatusSeeOther)
			return
		}

		render(w, landingView, view{})
	}
}

// login, logout ------------------------------------------

type loginData struct {
	Failed bool
}

func getLogin(auth *auth) http.HandlerFunc {
	loginView := compileTemplate("get_login.html")

	return func(w http.ResponseWriter, r *http.Request) {
		ok, err := auth.authenticate(w, r)
		if err != nil {
			sendServerError(w, r, err)
			return
		}

		if ok {
			http.Redirect(w, r, "/counters/", http.StatusSeeOther)
			return
		}

		render(w, loginView, view{Title: "Log in", Data: loginData{Failed: r.URL.Query().Has("failed")}})
	}
}

func postLogin(auth *auth) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !auth.ok(r.PostFormValue("username"), r.PostFormValue("password")) {
			http.Redirect(w, r, "/login?failed=1", http.StatusSeeOther)
			return
		}

		if err := auth.login(w, r); err != nil {
			sendServerError(w, r, err)
			return
		}

		http.Redirect(w, r, "/counters/", http.StatusSeeOther)
	}
}

func postLogout(auth *auth) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := auth.logout(w, r); err != nil {
			sendServerError(w, r, err)
			return
		}

		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}

// counters -----------------------------------------------

func getCounters(store *store) http.HandlerFunc {
	countersView := compileTemplate("get_counters.html")

	return func(w http.ResponseWriter, r *http.Request) {
		counters, err := store.GetCounters(r.Context())
		if err != nil {
			sendServerError(w, r, err)
			return
		}

		render(w, countersView, view{Title: "Counters", Data: counters})
	}
}

func postCounters(store *store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := store.CreateCounter(r.Context())
		if err != nil {
			sendServerError(w, r, err)
			return
		}

		http.Redirect(w, r, "/counters/"+id+"/", http.StatusSeeOther)
	}
}

type counterData struct {
	Counter  Counter
	Updates  []CounterUpdate
	Week     []CounterUpdate
	Year     int
	MinCount int64
	MaxCount int64
}

func getCounter(store *store) http.HandlerFunc {
	counterView := compileTemplate("get_counter.html")

	return func(w http.ResponseWriter, r *http.Request) {
		counter, err := store.GetCounter(r.Context(), r.PathValue("id"))
		if err != nil {
			sendStoreError(w, r, err)
			return
		}

		updates, err := store.GetCounterUpdates(r.Context(), counter.ID)
		if err != nil {
			sendStoreError(w, r, err)
			return
		}

		title := counter.Name
		if title == "" {
			title = "Unnamed"
		}

		now := time.Now().In(store.location)

		render(w, counterView, view{Title: title, Data: counterData{
			Counter:  counter,
			Updates:  updates,
			Week:     lastSevenDays(updates, now),
			Year:     now.Year(),
			MinCount: minCount,
			MaxCount: maxCount,
		}})
	}
}

func lastSevenDays(updates []CounterUpdate, now time.Time) []CounterUpdate {
	year, month, day := now.Date()
	week := make([]CounterUpdate, 7)

	for i := range week {
		week[i].Day = time.Date(year, month, day-6+i, 0, 0, 0, 0, time.UTC)

		for _, u := range updates {
			if u.Day.Equal(week[i].Day) {
				week[i].Delta = u.Delta
			}
		}
	}

	return week
}

func postCounter(store *store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		count, countErr := parseCount(r.PostFormValue("count"))
		original, originalErr := parseCount(r.PostFormValue("original_count"))

		if countErr != nil || originalErr != nil {
			http.Error(w, "invalid count", http.StatusBadRequest)
			return
		}

		name := strings.TrimSpace(r.PostFormValue("name"))
		if err := store.UpdateCounter(r.Context(), r.PathValue("id"), name, count-original); err != nil {
			sendStoreError(w, r, err)
			return
		}

		http.Redirect(w, r, "/counters/", http.StatusSeeOther)
	}
}

func deleteCounter(store *store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := store.DeleteCounter(r.Context(), r.PathValue("id")); err != nil {
			sendStoreError(w, r, err)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func parseCount(value string) (int64, error) {
	count, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, err
	}
	if count < minCount || count > maxCount {
		return 0, strconv.ErrRange
	}
	return count, nil
}

// utils --------------------------------------------------

func sendStoreError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}

	sendServerError(w, r, err)
}

func sendServerError(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
