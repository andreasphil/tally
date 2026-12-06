package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	port, ok := os.LookupEnv("PORT")
	if !ok {
		port = "7411"
	}

	log.Printf("serving at http://localhost:%v", port)

	router := newRouter(newStore())
	log.Fatal(http.ListenAndServe("localhost:"+port, router))
}
