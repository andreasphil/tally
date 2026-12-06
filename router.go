package main

import "net/http"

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
		render(w, countersPage, page{Title: "Counters", Data: store.List()})
	}
}
