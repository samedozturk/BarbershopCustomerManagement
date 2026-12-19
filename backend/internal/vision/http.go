package vision

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"barbershop/internal/auth"
	"barbershop/internal/platform/database"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type handler struct {
	db    *database.DB
	scans *ScanQueue
}

type apiError struct {
	status int
	code   string
}

func (e apiError) Error() string { return e.code }

var (
	badInput    = apiError{400, "invalid_input"}
	forbidden   = apiError{403, "forbidden"}
	notFound    = apiError{404, "not_found"}
	changed     = apiError{409, "assignment_changed"}
	uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var failure apiError
	if !errors.As(err, &failure) {
		slog.ErrorContext(r.Context(), "vision request failed", "route", r.Pattern)
		failure = apiError{500, "internal_error"}
	}
	write(w, failure.status, map[string]string{"error": failure.code, "code": failure.code})
}

func decode(w http.ResponseWriter, r *http.Request, value any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(value) != nil || decoder.Decode(new(any)) != io.EOF {
		return badInput
	}
	return nil
}

func id(raw string) int64 {
	value, _ := strconv.ParseInt(raw, 10, 64)
	return value
}

func uniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

type member struct {
	ID   int64
	Role string
}

func activeMember(ctx context.Context, tx pgx.Tx, business, user int64) (member, error) {
	return lockActiveMember(ctx, tx, business, user, "FOR SHARE")
}

func lockActiveMember(ctx context.Context, tx pgx.Tx, business, user int64, lock string) (member, error) {
	var m member
	err := tx.QueryRow(ctx, `SELECT id,role FROM business_memberships
		WHERE business_id=$1 AND user_id=$2 AND removed_at IS NULL `+lock, business, user).Scan(&m.ID, &m.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		err = forbidden
	}
	return m, err
}

func lockBusiness(ctx context.Context, tx pgx.Tx, business int64) error {
	var existing int64
	err := tx.QueryRow(ctx, "SELECT id FROM businesses WHERE id=$1 FOR SHARE", business).Scan(&existing)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound
	}
	return err
}

type result struct {
	status int
	value  any
}
type operation func(http.ResponseWriter, *http.Request, pgx.Tx, int64, member) (result, error)

func (h handler) route(internal bool, op operation) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		business := id(r.PathValue("businessID"))
		discovery := internal && r.Method == http.MethodGet
		if internal && !discovery {
			business = id(r.Header.Get("X-Vision-Business"))
		}
		if !discovery && business <= 0 {
			writeError(w, r, badInput)
			return
		}
		ctx := r.Context()
		err := func() error {
			tx, err := h.db.Begin(ctx)
			if err != nil {
				return err
			}
			defer tx.Rollback(context.Background())
			if !discovery {
				if err := lockBusiness(ctx, tx, business); err != nil {
					return err
				}
			}
			var m member
			if !internal {
				user, ok := auth.UserID(ctx)
				if !ok {
					return apiError{401, "authentication_required"}
				}
				if r.Method == http.MethodDelete && r.PathValue("businessID") != "" &&
					r.Pattern == "DELETE /api/businesses/{businessID}/employees/me/face-enrollments" {
					m, err = lockActiveMember(ctx, tx, business, user, "FOR UPDATE")
				} else {
					m, err = activeMember(ctx, tx, business, user)
				}
				if err != nil {
					return err
				}
			}
			response, err := op(w, r, tx, business, m)
			if err != nil {
				return err
			}
			if err := tx.Commit(ctx); err != nil {
				return err
			}
			if response.status == 204 {
				w.WriteHeader(204)
			} else {
				write(w, response.status, response.value)
			}
			return nil
		}()
		if err != nil {
			writeError(w, r, err)
		}
	}
}

func Register(mux *http.ServeMux, db *database.DB, requireAuth func(http.Handler) http.Handler, scans *ScanQueue) {
	h := handler{db: db, scans: scans}
	const prefix = " /api/businesses/{businessID}"
	for path, op := range map[string]operation{
		"GET" + prefix + "/chair-status":                                      h.chairStatus,
		"GET" + prefix + "/service-chairs":                                    h.listChairs,
		"PUT" + prefix + "/service-chairs/{membershipID}":                     h.changeChair,
		"DELETE" + prefix + "/service-chairs/{membershipID}":                  h.changeChair,
		"POST" + prefix + "/employees/{membershipID}/face-enrollment-request": retiredFaceAction,
		"GET" + prefix + "/employees/me/face-enrollment-request": func(http.ResponseWriter, *http.Request, pgx.Tx, int64, member) (result, error) {
			return result{200, map[string]bool{"requested": false}}, nil
		},
		"POST" + prefix + "/employees/{employee}/face-enrollments":       retiredFaceAction,
		"GET" + prefix + "/employees/{employee}/face-enrollments/{id}":   retiredFaceAction,
		"DELETE" + prefix + "/employees/me/face-enrollments":             h.removeEmployeeFaces,
		"GET" + prefix + "/employees/me/face-status":                     h.employeeFaceStatus,
		"GET" + prefix + "/face-enrollment-sources":                      h.sources,
		"POST" + prefix + "/customers/{customerID}/face-enrollments":     h.createJob,
		"GET" + prefix + "/customers/{customerID}/face-enrollments/{id}": h.jobStatus,
	} {
		mux.Handle(path, requireAuth(h.route(false, op)))
	}
	mux.Handle("POST"+prefix+"/employees/me/face-scan", requireAuth(http.HandlerFunc(h.scanEmployeeFace)))
}

func retiredFaceAction(http.ResponseWriter, *http.Request, pgx.Tx, int64, member) (result, error) {
	return result{}, apiError{409, "employee_face_update_required"}
}

func (h handler) internalMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/phone-scans", h.takePhoneScan)
	mux.HandleFunc("POST /v1/phone-scans/{id}", h.completePhoneScan)
	mux.HandleFunc("POST /v1/chair-status", h.route(true, h.updateStatus))
	mux.HandleFunc("GET /v1/work", h.route(true, h.work))
	mux.HandleFunc("POST /v1/enrollments/{id}/result", h.route(true, h.completeJob))
	mux.HandleFunc("POST /v1/match", h.route(true, h.match))
	mux.HandleFunc("POST /v1/sessions", h.route(true, h.session))
	mux.HandleFunc("POST /v1/sessions/{id}/samples", h.route(true, h.samples))
	mux.HandleFunc("POST /v1/sessions/{event}/hold-return", h.route(true, h.holdReturn))
	mux.HandleFunc("POST /v1/boundaries/{event}/release", h.route(true, h.releaseBoundary))
	return mux
}

func internalServer(h handler) *http.Server {
	return &http.Server{Handler: h.internalMux(), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second}
}
