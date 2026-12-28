package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"
	_ "time/tzdata"
)

const (
	readTimeout = 10 * time.Second
	idleTimeout = 2 * time.Minute
	defaultPort = "7411"
)

type config struct {
	host          string
	port          string
	username      string
	passwordHash  string
	secureCookies bool
	location      *time.Location
	databasePath  string
}

func main() {
	cfg, err := configure()
	if err != nil {
		log.Fatal(err)
	}

	store, err := openStore(cfg.databasePath, cfg.location)
	if err != nil {
		log.Fatal(err)
	}

	auth, err := newAuth(store, cfg.username, cfg.passwordHash, cfg.secureCookies)
	if err != nil {
		log.Fatal(err)
	}

	server := &http.Server{
		Addr:        net.JoinHostPort(cfg.host, cfg.port),
		Handler:     newRouter(store, auth),
		ReadTimeout: readTimeout,
		IdleTimeout: idleTimeout,
	}

	log.Printf("listening on %v", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func configure() (config, error) {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	location, err := time.LoadLocation(requireEnv("TZ"))
	if err != nil {
		return config{}, fmt.Errorf("invalid TZ: %v", err)
	}

	return config{
		host:          os.Getenv("HOST"),
		port:          port,
		username:      requireEnv("AUTH_USERNAME"),
		passwordHash:  requireEnv("AUTH_PASSWORD_HASH"),
		secureCookies: os.Getenv("SECURE_COOKIES") != "false",
		location:      location,
		databasePath:  requireEnv("DATABASE_PATH"),
	}, nil
}

func requireEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("%s must be set", name)
	}

	return value
}
