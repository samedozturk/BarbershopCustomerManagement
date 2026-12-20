package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"barbershop/internal/auth"
	"barbershop/internal/business"
	"barbershop/internal/customers"
	"barbershop/internal/health"
	"barbershop/internal/notifications"
	"barbershop/internal/platform/database"
	"barbershop/internal/platform/ratelimit"
	"barbershop/internal/prediction"
	"barbershop/internal/services"
	"barbershop/internal/swagger"
	"barbershop/internal/vision"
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

	sendResetMail, err := auth.NewResendSender(os.Getenv("RESEND_API_KEY"), os.Getenv("RESEND_FROM"))
	if err != nil {
		return err
	}
	db, err := database.New(os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()

	visionConfig, err := vision.LoadConfig()
	if err != nil {
		return err
	}
	scans := vision.NewScanQueue()
	stopVision, err := vision.Start(db, visionConfig, scans)
	if err != nil {
		return err
	}
	defer stopVision()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		if err := vision.ReconcilePending(ctx, db); err != nil && ctx.Err() == nil {
			slog.Error("pending session reconciliation failed", "error", err)
		}
		notifications.Run(ctx, db, os.Getenv("EXPO_ACCESS_TOKEN"))
	}()
	defer func() {
		cancel()
		<-workerDone
	}()
	slog.Info("api started", "address", "http://localhost:8080")
	mux := newMux(ctx, db, secret, sendResetMail, scans)

	server := &http.Server{Addr: ":8080", Handler: logRequests(mux)}
	shutdownDone := make(chan error, 1)
	go func() {
		<-ctx.Done()
		shutdown, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		shutdownDone <- server.Shutdown(shutdown)
	}()
	err = server.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return <-shutdownDone
	}
	return err
}

func newMux(ctx context.Context, db *database.DB, secret string, sendResetMail func(context.Context, string, string) error, queues ...*vision.ScanQueue) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("GET /api/health", health.NewHandler(db))
	mux.Handle("GET /swagger/", http.StripPrefix("/swagger/", swagger.NewHandler()))
	authHandler := auth.NewHandler(db, secret)
	var scans *vision.ScanQueue
	if len(queues) == 1 {
		scans = queues[0]
	}
	vision.Register(mux, db, authHandler.RequireAuth, scans)
	businessHandler := business.NewHandler(db)
	serviceHandler := services.NewHandler(db)
	visitHandler := visits.NewHandler(db)
	customerHandler := customers.NewHandler(db)
	mux.Handle("POST /api/auth/register", ratelimit.New(5, time.Minute).Wrap(authHandler.Register()))
	mux.Handle("POST /api/auth/login", ratelimit.New(10, time.Minute).Wrap(authHandler.Login()))
	mux.Handle("GET /api/auth/me", authHandler.Me())
	mux.Handle("POST /api/auth/password/reset/request", ratelimit.New(3, time.Minute).Wrap(authHandler.RequestPasswordReset(ctx, sendResetMail)))
	mux.Handle("POST /api/auth/password/reset", ratelimit.New(5, time.Minute).Wrap(authHandler.ResetPassword()))
	mux.Handle("DELETE /api/auth/me", ratelimit.New(5, time.Minute).Wrap(authHandler.RequireAuth(authHandler.DeleteAccount())))
	mux.Handle("POST /api/push-tokens", authHandler.RequireAuth(notifications.Tokens(db)))
	mux.Handle("DELETE /api/push-tokens", authHandler.RequireAuth(notifications.Tokens(db)))
	mux.Handle("GET /api/businesses", authHandler.RequireAuth(businessHandler.List()))
	mux.Handle("POST /api/businesses", authHandler.RequireAuth(businessHandler.Create()))
	mux.Handle("DELETE /api/businesses/{businessID}", authHandler.RequireAuth(businessHandler.Delete()))
	mux.Handle("GET /api/businesses/{businessID}/employees", authHandler.RequireAuth(businessHandler.Employees()))
	mux.Handle("DELETE /api/businesses/{businessID}/employees/{membershipID}", authHandler.RequireAuth(businessHandler.Employees()))
	mux.Handle("POST /api/businesses/{businessID}/invitations", authHandler.RequireAuth(businessHandler.CreateInvitation()))
	mux.Handle("GET /api/businesses/{businessID}/invitations", authHandler.RequireAuth(businessHandler.ListInvitations()))
	mux.Handle("DELETE /api/businesses/{businessID}/invitations/{invitationID}", authHandler.RequireAuth(businessHandler.RevokeInvitation()))
	mux.Handle("POST /api/invitations/accept", ratelimit.New(10, time.Minute).Wrap(authHandler.RequireAuth(businessHandler.AcceptInvitation())))
	mux.Handle("GET /api/businesses/{businessID}/services", authHandler.RequireAuth(serviceHandler.List()))
	mux.Handle("POST /api/businesses/{businessID}/services", authHandler.RequireAuth(serviceHandler.Create()))
	mux.Handle("PUT /api/businesses/{businessID}/services/{serviceID}", authHandler.RequireAuth(serviceHandler.Update()))
	// İnsan kullanımı: mevcut müşteriyi arama ve ziyaret kaydı.
	mux.Handle("GET /api/businesses/{businessID}/customers/{customerID}/card", authHandler.RequireAuth(customerHandler.Card()))
	mux.Handle("PUT /api/businesses/{businessID}/customers/{customerID}/note", authHandler.RequireAuth(customerHandler.SaveNote()))
	mux.Handle("GET /api/businesses/{businessID}/customers/{customerID}/duplicates", authHandler.RequireAuth(customerHandler.Duplicates()))
	mux.Handle("POST /api/businesses/{businessID}/customers/{customerID}/merge-guest", authHandler.RequireAuth(customerHandler.MergeGuest()))
	mux.Handle("GET /api/businesses/{businessID}/daily-summary", authHandler.RequireAuth(visitHandler.DailySummary()))
	mux.Handle("GET /api/businesses/{businessID}/customers", authHandler.RequireAuth(customerHandler.Search()))
	mux.Handle("POST /api/businesses/{businessID}/customers", authHandler.RequireAuth(customerHandler.Create()))
	mux.Handle("GET /api/businesses/{businessID}/customers/{customerID}", authHandler.RequireAuth(customerHandler.Get()))
	mux.Handle("GET /api/businesses/{businessID}/customers/return-candidates", authHandler.RequireAuth(customerHandler.ReturnCandidates()))
	mux.Handle("GET /api/businesses/{businessID}/customers/upcoming-returns", authHandler.RequireAuth(customerHandler.UpcomingReturns()))
	mux.Handle("GET /api/businesses/{businessID}/customers/segment-counts", authHandler.RequireAuth(customerHandler.SegmentCounts()))
	mux.Handle("PUT /api/businesses/{businessID}/customers/{customerID}", authHandler.RequireAuth(customerHandler.ChangeCustomer()))
	mux.Handle("DELETE /api/businesses/{businessID}/customers/{customerID}", authHandler.RequireAuth(customerHandler.ChangeCustomer()))
	mux.Handle("GET /api/businesses/{businessID}/customers/{customerID}/visits", authHandler.RequireAuth(visitHandler.ListCustomerVisits()))
	mux.Handle("GET /api/businesses/{businessID}/visits", authHandler.RequireAuth(visitHandler.ListVisits()))
	mux.Handle("GET /api/businesses/{businessID}/revenue-summary", authHandler.RequireAuth(visitHandler.RevenueSummary()))
	mux.Handle("GET /api/businesses/{businessID}/visit-statistics", authHandler.RequireAuth(visitHandler.Statistics()))
	mux.Handle("GET /api/businesses/{businessID}/forecasts/weekly", authHandler.RequireAuth(prediction.Weekly(db)))
	mux.Handle("GET /api/businesses/{businessID}/alerts", authHandler.RequireAuth(prediction.WeeklyAlerts(db)))
	mux.Handle("POST /api/businesses/{businessID}/alerts/{weekStart}/seen", authHandler.RequireAuth(prediction.MarkWeeklyAlertSeen(db)))
	mux.Handle("GET /api/businesses/{businessID}/forecasts/business", authHandler.RequireAuth(prediction.Business(db)))
	mux.Handle("GET /api/businesses/{businessID}/forecasts/intraday", authHandler.RequireAuth(prediction.Intraday(db)))
	mux.Handle("GET /api/businesses/{businessID}/forecasts/activity", authHandler.RequireAuth(prediction.Activity(db)))
	mux.Handle("GET /api/businesses/{businessID}/customers/{customerID}/forecasts/return", authHandler.RequireAuth(prediction.CustomerReturn(db)))
	mux.Handle("POST /api/businesses/{businessID}/visits", authHandler.RequireAuth(visitHandler.CreateManualVisit()))
	mux.Handle("PATCH /api/businesses/{businessID}/visits/{visitID}", authHandler.RequireAuth(visitHandler.ChangeVisit()))
	mux.Handle("PUT /api/businesses/{businessID}/visits/{visitID}/return-rating", authHandler.RequireAuth(visitHandler.RateReturn()))
	mux.Handle("DELETE /api/businesses/{businessID}/visits/{visitID}", authHandler.RequireAuth(visitHandler.ChangeVisit()))
	mux.Handle("GET /api/businesses/{businessID}/service-sessions", authHandler.RequireAuth(visitHandler.ListSessions()))
	mux.Handle("POST /api/businesses/{businessID}/service-sessions/{sessionID}/confirm", authHandler.RequireAuth(visitHandler.ConfirmSession()))
	mux.Handle("POST /api/businesses/{businessID}/service-sessions/dismiss-batch", authHandler.RequireAuth(visitHandler.DismissBatch()))
	mux.Handle("POST /api/businesses/{businessID}/service-sessions/{sessionID}/restore", authHandler.RequireAuth(visitHandler.RestoreSession()))
	mux.Handle("POST /api/businesses/{businessID}/service-sessions/{sessionID}/dismiss", authHandler.RequireAuth(visitHandler.DismissSession()))
	mux.Handle("POST /api/businesses/{businessID}/service-sessions/{sessionID}/resolve-boundary", authHandler.RequireAuth(visitHandler.ResolveBoundary()))
	// AI entegrasyonu: müşteri vektör adayı arama ve tamamlanan oturumu onaya sunma.
	mux.Handle("POST /api/businesses/{businessID}/ai/customer-match", authHandler.RequireAuth(customerHandler.MatchFace()))
	mux.Handle("POST /api/businesses/{businessID}/ai/service-sessions", authHandler.RequireAuth(visitHandler.CreateSession()))

	return mux
}

// shortcut: current endpoints don't stream or hijack; forward optional ResponseWriter interfaces if that changes.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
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
			slog.String("path", r.Pattern),
			slog.Int("status", status),
			slog.Duration("duration", time.Since(started)),
		)
	})
}
