package main

import (
	"log"
	"net/http"
	"os"

	"barbershop/internal/health"
	"barbershop/internal/platform/database"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	db, err := database.New(os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()

	mux := http.NewServeMux()
	mux.Handle("GET /api/health", health.NewHandler(db))

	log.Println("API http://localhost:8080 adresinde çalışıyor")
	return http.ListenAndServe(":8080", mux)
}
