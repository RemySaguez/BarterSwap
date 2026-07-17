// Package main wires the BarterSwap HTTP API to PostgreSQL.
package main

import (
	"database/sql"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/lib/pq"
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is required, for example: postgres://postgres:postgres@localhost:5432/barterswap?sslmode=disable")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := pingWithRetry(db, 20, time.Second); err != nil {
		log.Fatal(err)
	}
	store := NewPostgresStore(db)
	api := NewAPI(NewBarterService(store))
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	server := &http.Server{
		Addr:              addr,
		Handler:           api,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("BarterSwap is listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}

func pingWithRetry(db *sql.DB, attempts int, delay time.Duration) error {
	var err error
	for i := 0; i < attempts; i++ {
		err = db.Ping()
		if err == nil {
			return nil
		}
		log.Printf("database unavailable, retrying in %s: %v", delay, err)
		time.Sleep(delay)
	}
	return err
}
