package main

import (
	"log"
	"net"
	"net/http"
	"os"
	"time"
	_ "time/tzdata"
)

func main() {
	location, err := time.LoadLocation(requireEnv("TZ"))
	if err != nil {
		log.Fatalf("invalid TZ: %v", err)
	}

	store, err := openStore(requireEnv("DATABASE_PATH"), location)
	if err != nil {
		log.Fatal(err)
	}

	auth, err := newAuth(
		store,
		requireEnv("AUTH_USERNAME"),
		requireEnv("AUTH_PASSWORD_HASH"),
		os.Getenv("INSECURE_COOKIES") != "true",
	)
	if err != nil {
		log.Fatal(err)
	}

	port, ok := os.LookupEnv("PORT")
	if !ok {
		port = "7411"
	}

	server := &http.Server{
		Addr:              net.JoinHostPort(os.Getenv("HOST"), port),
		Handler:           newRouter(store, auth),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("listening on %v", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func requireEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("%s must be set", name)
	}
	return value
}
