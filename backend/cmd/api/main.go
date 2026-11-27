package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"barbershop/internal/auth"
	"barbershop/internal/business"
	"barbershop/internal/customers"
	"barbershop/internal/health"
	"barbershop/internal/platform/database"
	"barbershop/internal/platform/ratelimit"
	"barbershop/internal/services"
	"barbershop/internal/swagger"
	"barbershop/internal/visits"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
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
	mux.Handle("GET /swagger/", http.StripPrefix("/swagger/", swagger.NewHandler()))
	authHandler := auth.NewHandler(db, os.Getenv("JWT_SECRET"))
	businessHandler := business.NewHandler(db)
	serviceHandler := services.NewHandler(db)
	visitHandler := visits.NewHandler(db)
	customerHandler := customers.NewHandler(db)
	mux.Handle("POST /api/auth/register", ratelimit.New(5, time.Minute).Wrap(authHandler.Register()))
	mux.Handle("POST /api/auth/login", ratelimit.New(10, time.Minute).Wrap(authHandler.Login()))
	mux.Handle("GET /api/auth/me", authHandler.Me())
	mux.Handle("GET /api/businesses", authHandler.RequireAuth(businessHandler.List()))
	mux.Handle("POST /api/businesses", authHandler.RequireAuth(businessHandler.Create()))
	mux.Handle("DELETE /api/businesses/{businessID}", authHandler.RequireAuth(businessHandler.Delete()))
	mux.Handle("POST /api/businesses/{businessID}/invitations", authHandler.RequireAuth(businessHandler.CreateInvitation()))
	mux.Handle("GET /api/businesses/{businessID}/invitations", authHandler.RequireAuth(businessHandler.ListInvitations()))
	mux.Handle("DELETE /api/businesses/{businessID}/invitations/{invitationID}", authHandler.RequireAuth(businessHandler.RevokeInvitation()))
	mux.Handle("POST /api/invitations/accept", ratelimit.New(10, time.Minute).Wrap(authHandler.RequireAuth(businessHandler.AcceptInvitation())))
	mux.Handle("GET /api/businesses/{businessID}/services", authHandler.RequireAuth(serviceHandler.List()))
	mux.Handle("POST /api/businesses/{businessID}/services", authHandler.RequireAuth(serviceHandler.Create()))
	mux.Handle("PUT /api/businesses/{businessID}/services/{serviceID}", authHandler.RequireAuth(serviceHandler.Update()))
	// İnsan kullanımı: mevcut müşteriyi arama ve ziyaret kaydı.
	mux.Handle("GET /api/businesses/{businessID}/customers", authHandler.RequireAuth(customerHandler.Search()))
	mux.Handle("GET /api/businesses/{businessID}/customers/{customerID}/visits", authHandler.RequireAuth(visitHandler.ListCustomerVisits()))
	mux.Handle("GET /api/businesses/{businessID}/visits", authHandler.RequireAuth(visitHandler.ListVisits()))
	mux.Handle("POST /api/businesses/{businessID}/visits", authHandler.RequireAuth(visitHandler.CreateManualVisit()))
	mux.Handle("GET /api/businesses/{businessID}/service-sessions", authHandler.RequireAuth(visitHandler.ListSessions()))
	mux.Handle("POST /api/businesses/{businessID}/service-sessions/{sessionID}/confirm", authHandler.RequireAuth(visitHandler.ConfirmSession()))
	mux.Handle("POST /api/businesses/{businessID}/service-sessions/{sessionID}/dismiss", authHandler.RequireAuth(visitHandler.DismissSession()))
	// AI entegrasyonu: müşteri vektör adayı arama ve tamamlanan oturumu onaya sunma.
	mux.Handle("POST /api/businesses/{businessID}/ai/customer-match", authHandler.RequireAuth(customerHandler.MatchFace()))
	mux.Handle("POST /api/businesses/{businessID}/ai/service-sessions", authHandler.RequireAuth(visitHandler.CreateSession()))

	slog.Info("api started", "address", "http://localhost:8080")
	return http.ListenAndServe(":8080", logRequests(mux))
}

// shortcut: current endpoints don't stream or hijack; forward optional ResponseWriter interfaces if that changes.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		response := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(response, r)

		status := response.status
		if status == 0 {
			status = http.StatusOK
		}
		level := slog.LevelInfo
		if status >= http.StatusInternalServerError {
			level = slog.LevelError
		} else if status >= http.StatusBadRequest {
			level = slog.LevelWarn
		}
		slog.LogAttrs(r.Context(), level, "http request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", status),
			slog.Duration("duration", time.Since(started)),
		)
	})
}
