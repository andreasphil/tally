package main

import (
	"log"
	"net/http"
)

func newRouter(store *store) http.Handler {
	router := http.NewServeMux()

	router.HandleFunc("GET /{$}", getLanding(store))
	router.HandleFunc("GET /counters/{$}", getCounters(store))
	router.Handle("GET /static/", http.FileServerFS(static))

	return router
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

func serverError(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
