package main

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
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
	landingPage := compileTemplate("get_landing.html")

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

		render(w, landingPage, page{})
	}
}

// login, logout ------------------------------------------

type loginData struct {
	Username string
	Failed   bool
}

func getLogin(auth *auth) http.HandlerFunc {
	loginPage := compileTemplate("get_login.html")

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

		render(w, loginPage, page{Title: "Log in", Data: loginData{}})
	}
}

func postLogin(auth *auth) http.HandlerFunc {
	loginPage := compileTemplate("get_login.html")

	return func(w http.ResponseWriter, r *http.Request) {
		username := r.PostFormValue("username")

		if !auth.ok(username, r.PostFormValue("password")) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			render(w, loginPage, page{Title: "Log in", Data: loginData{Username: username, Failed: true}})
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
	countersPage := compileTemplate("get_counters.html")

	return func(w http.ResponseWriter, r *http.Request) {
		counters, err := store.GetCounters(r.Context())
		if err != nil {
			sendServerError(w, r, err)
			return
		}

		render(w, countersPage, page{Title: "Counters", Data: counters})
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
	MinCount int64
	MaxCount int64
}

func getCounter(store *store) http.HandlerFunc {
	counterPage := compileTemplate("get_counter.html")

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

		render(w, counterPage, page{Title: title, Data: counterData{
			Counter:  counter,
			Updates:  updates,
			MinCount: minCount,
			MaxCount: maxCount,
		}})
	}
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
