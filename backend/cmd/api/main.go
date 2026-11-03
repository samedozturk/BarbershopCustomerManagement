package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"barbershop/internal/auth"
	"barbershop/internal/health"
	"barbershop/internal/platform/database"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		return fmt.Errorf("JWT_SECRET en az 32 karakter olmalı")
	}

	db, err := database.New(os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()

	mux := http.NewServeMux()
	mux.Handle("GET /api/health", health.NewHandler(db))
	authHandler := auth.NewHandler(db, os.Getenv("JWT_SECRET"))
	mux.Handle("POST /api/auth/register", authHandler.Register())
	mux.Handle("POST /api/auth/login", authHandler.Login())

	log.Println("API http://localhost:8080 adresinde çalışıyor")
	return http.ListenAndServe(":8080", mux)
}
