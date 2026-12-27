package main

import (
	"log"
	"net/http"
)

func newRouter(store *store) http.Handler {
	router := http.NewServeMux()

	router.Handle("/{$}", http.RedirectHandler("/counters/", http.StatusTemporaryRedirect))
	router.HandleFunc("GET /counters/{$}", getCounters(store))
	router.Handle("GET /static/", http.FileServerFS(static))

	return router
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
