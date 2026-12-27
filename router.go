package main

import (
	"log"
	"net/http"
)

const maxBodyBytes = 64 << 10

func newRouter(store *store, auth *auth) http.Handler {
	private := http.NewServeMux()
	private.HandleFunc("GET /counters/{$}", getCounters(store))
	private.HandleFunc("POST /counters/{$}", postCounters(store))

	router := http.NewServeMux()

	router.HandleFunc("GET /{$}", getLanding(store))
	router.HandleFunc("GET /login", getLogin(auth))
	router.HandleFunc("POST /login", postLogin(auth))
	router.HandleFunc("POST /logout", postLogout(auth))
	router.Handle("GET /static/", http.FileServerFS(static))
	router.Handle("/", auth.require(private))

	return http.MaxBytesHandler(http.NewCrossOriginProtection().Handler(router), maxBodyBytes)
}

func getLanding(store *store) http.HandlerFunc {
	landingPage := compileTemplate("get_landing.html")

	return func(w http.ResponseWriter, r *http.Request) {
		hasCounters, err := store.HasCounters(r.Context())
		if err != nil {
			serverError(w, r, err)
			return
		}

		if hasCounters {
			http.Redirect(w, r, "/counters/", http.StatusSeeOther)
			return
		}

		render(w, landingPage, page{})
	}
}

type loginData struct {
	Username string
	Failed   bool
}

func getLogin(auth *auth) http.HandlerFunc {
	loginPage := compileTemplate("get_login.html")

	return func(w http.ResponseWriter, r *http.Request) {
		ok, err := auth.authenticate(w, r)
		if err != nil {
			serverError(w, r, err)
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

		if !auth.verify(username, r.PostFormValue("password")) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			render(w, loginPage, page{Title: "Log in", Data: loginData{Username: username, Failed: true}})
			return
		}

		if err := auth.login(w, r); err != nil {
			serverError(w, r, err)
			return
		}

		http.Redirect(w, r, "/counters/", http.StatusSeeOther)
	}
}

func postLogout(auth *auth) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := auth.logout(w, r); err != nil {
			serverError(w, r, err)
			return
		}

		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}

func getCounters(store *store) http.HandlerFunc {
	countersPage := compileTemplate("get_counters.html")

	return func(w http.ResponseWriter, r *http.Request) {
		counters, err := store.ListCounters(r.Context())
		if err != nil {
			serverError(w, r, err)
			return
		}

		render(w, countersPage, page{Title: "Counters", Data: counters})
	}
}

func postCounters(store *store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := store.CreateCounter(r.Context())
		if err != nil {
			serverError(w, r, err)
			return
		}

		http.Redirect(w, r, "/counters/"+id+"/", http.StatusSeeOther)
	}
}

func serverError(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
