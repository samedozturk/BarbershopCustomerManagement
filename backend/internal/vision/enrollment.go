package vision

import (
	"context"
	"errors"
	"net/http"
	"time"

	"barbershop/internal/customers"
	"github.com/jackc/pgx/v5"
)

type job struct {
	ID      string    `json:"id"`
	Status  string    `json:"status"`
	Expires time.Time `json:"expires_at"`
	Error   *string   `json:"error_code"`
}

type jobDetails struct {
	job
	customer, requester int64
	assignment          string
}

func readJob(ctx context.Context, tx pgx.Tx, business int64, jobID, lock string) (jobDetails, error) {
	var j jobDetails
	err := tx.QueryRow(ctx, `SELECT id::text,status,expires_at,error_code,COALESCE(customer_id,0),requested_by_membership_id,assignment_id::text
		FROM face_enrollment_jobs WHERE business_id=$1 AND id=$2`+lock, business, jobID).
		Scan(&j.ID, &j.Status, &j.Expires, &j.Error, &j.customer, &j.requester, &j.assignment)
	if errors.Is(err, pgx.ErrNoRows) {
		err = notFound
	}
	return j, err
}

func expireJobs(ctx context.Context, tx pgx.Tx, business int64) error {
	_, err := tx.Exec(ctx, `UPDATE face_enrollment_jobs SET status='expired',error_code='expired',finished_at=now()
		WHERE business_id=$1 AND status='pending' AND expires_at<=now()`, business)
	return err
}

func (h handler) sources(_ http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, m member) (result, error) {
	type source struct {
		ID    string `json:"assignment_id"`
		Label string `json:"label"`
	}
	rows, err := tx.Query(r.Context(), `SELECT c.assignment_id::text,u.email FROM service_chairs c
		JOIN business_memberships m ON m.business_id=c.business_id AND m.id=c.membership_id
		JOIN users u ON u.id=m.user_id WHERE c.business_id=$1 AND c.stream_url IS NOT NULL
		AND m.removed_at IS NULL AND (($2='owner' AND $4=false) OR m.id=$3) ORDER BY m.id`, business, m.Role, m.ID, r.URL.Query().Get("self") == "1")
	if err != nil {
		return result{}, err
	}
	defer rows.Close()
	items := []source{}
	for rows.Next() {
		var s source
		if err := rows.Scan(&s.ID, &s.Label); err != nil {
			return result{}, err
		}
		items = append(items, s)
	}
	return result{200, items}, rows.Err()
}

func (h handler) createJob(w http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, m member) (result, error) {
	var input struct {
		Assignment string `json:"assignment_id"`
		ID         string `json:"request_id"`
	}
	customer, validSubject := enrollmentCustomer(r)
	if decode(w, r, &input) != nil || !uuidPattern.MatchString(input.Assignment) || !uuidPattern.MatchString(input.ID) || !validSubject {
		return result{}, badInput
	}
	ctx := r.Context()
	existing, err := readJob(ctx, tx, business, input.ID, "")
	if err == nil {
		if existing.requester != m.ID {
			return result{}, notFound
		}
		if existing.customer != customer || existing.assignment != input.Assignment {
			return result{}, apiError{409, "request_conflict"}
		}
		return h.currentJob(ctx, tx, business, m, customer, input.ID)
	}
	if !errors.Is(err, notFound) {
		return result{}, err
	}
	a, err := lockAssignment(ctx, tx, business, input.Assignment)
	if err != nil {
		return result{}, err
	}
	if (customer == 0 || m.Role != "owner") && a.Membership.ID != m.ID {
		return result{}, forbidden
	}
	if err = checkEnrollmentSubject(ctx, tx, business, m, customer); err != nil {
		return result{}, err
	}
	if err = expireJobs(ctx, tx, business); err != nil {
		return result{}, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO face_enrollment_jobs(id,business_id,customer_id,requested_by_membership_id,assignment_id)
		VALUES($1,$2,NULLIF($3,0),$4,$5) ON CONFLICT DO NOTHING`, input.ID, business, customer, m.ID, a.ID)
	if err != nil {
		return result{}, err
	}
	j, err := readJob(ctx, tx, business, input.ID, "")
	if errors.Is(err, notFound) && tag.RowsAffected() == 0 {
		return result{}, apiError{409, "enrollment_busy"}
	}
	if err != nil {
		return result{}, err
	}
	if j.requester != m.ID {
		return result{}, notFound
	}
	if j.customer != customer || j.assignment != input.Assignment {
		return result{}, apiError{409, "request_conflict"}
	}
	return result{202, j.job}, nil
}

func (h handler) currentJob(ctx context.Context, tx pgx.Tx, business int64, m member, customer int64, jobID string) (result, error) {
	if err := checkEnrollmentSubject(ctx, tx, business, m, customer); err != nil {
		return result{}, err
	}
	if err := expireJobs(ctx, tx, business); err != nil {
		return result{}, err
	}
	j, err := readJob(ctx, tx, business, jobID, "")
	if err != nil {
		return result{}, err
	}
	if j.customer != customer || j.requester != m.ID {
		return result{}, notFound
	}
	return result{200, j.job}, nil
}

func (h handler) jobStatus(_ http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, m member) (result, error) {
	jobID := r.PathValue("id")
	customer, validSubject := enrollmentCustomer(r)
	if !uuidPattern.MatchString(jobID) || !validSubject {
		return result{}, badInput
	}
	return h.currentJob(r.Context(), tx, business, m, customer, jobID)
}

func enrollmentCustomer(r *http.Request) (int64, bool) {
	if r.PathValue("employee") == "me" {
		return 0, true
	}
	customer := id(r.PathValue("customerID"))
	return customer, customer > 0
}

func checkEnrollmentSubject(ctx context.Context, tx pgx.Tx, business int64, m member, customer int64) error {
	if customer == 0 {
		return nil
	}
	return checkCustomer(ctx, tx, business, m, customer)
}

func checkCustomer(ctx context.Context, tx pgx.Tx, business int64, m member, customer int64) error {
	err := customers.LockVisible(ctx, tx, business, m.ID, m.Role, customer)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound
	}
	return err
}

func (h handler) completeJob(w http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, _ member) (result, error) {
	var input struct {
		Assignment string      `json:"assignment_id"`
		Version    string      `json:"model_version"`
		Embedding  []float64   `json:"embedding"`
		Embeddings [][]float64 `json:"embeddings"`
		Error      string      `json:"error_code"`
	}
	jobID := r.PathValue("id")
	if decode(w, r, &input) != nil || !uuidPattern.MatchString(jobID) || !uuidPattern.MatchString(input.Assignment) {
		return result{}, badInput
	}
	var vectors []string
	samples := input.Embeddings
	if input.Embedding != nil {
		if samples != nil {
			return result{}, badInput
		}
		samples = [][]float64{input.Embedding}
	}
	for _, sample := range samples {
		vector, ok := embedding(input.Version, sample)
		if !ok {
			return result{}, badInput
		}
		vectors = append(vectors, vector)
	}
	switch input.Error {
	case "":
		if len(vectors) == 0 || len(vectors) > 5 {
			return result{}, badInput
		}
	case "camera_offline", "no_face", "ambiguous_face", "low_quality", "model_unavailable":
		if input.Version != "" || samples != nil {
			return result{}, badInput
		}
	default:
		return result{}, badInput
	}
	ctx := r.Context()
	j, err := readJob(ctx, tx, business, jobID, "")
	if err != nil {
		return result{}, err
	}
	if j.assignment != input.Assignment {
		return result{}, changed
	}
	if j.Status != "pending" {
		return result{200, j.job}, nil
	}
	var requester member
	err = tx.QueryRow(ctx, `SELECT id,role FROM business_memberships WHERE business_id=$1 AND id=$2
		AND removed_at IS NULL FOR SHARE`, business, j.requester).Scan(&requester.ID, &requester.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return result{}, changed
	}
	if err != nil {
		return result{}, err
	}
	assignment, err := lockAssignment(ctx, tx, business, j.assignment)
	if err != nil {
		return result{}, err
	}
	if j.customer == 0 && assignment.Membership.ID != requester.ID {
		return result{}, changed
	}
	if err = checkEnrollmentSubject(ctx, tx, business, requester, j.customer); err != nil {
		return result{}, err
	}
	j, err = readJob(ctx, tx, business, jobID, " FOR UPDATE")
	if err != nil {
		return result{}, err
	}
	if j.Status != "pending" {
		return result{200, j.job}, nil
	}
	var expired bool
	if err = tx.QueryRow(ctx, "SELECT $1::timestamptz <= clock_timestamp()", j.Expires).Scan(&expired); err != nil {
		return result{}, err
	}
	status, errorCode := "succeeded", input.Error
	switch {
	case expired:
		status, errorCode = "expired", "expired"
	case input.Error != "":
		status = "failed"
	case j.customer == 0:
		if len(vectors) < 3 {
			status, errorCode = "failed", "low_quality"
		} else if err = replaceEmployeeFaces(ctx, tx, business, j.requester, input.Version, vectors); err != nil {
			return result{}, err
		}
		if status == "succeeded" {
			if _, err := tx.Exec(ctx, `UPDATE business_memberships SET employee_face_requested_at=NULL WHERE business_id=$1 AND id=$2`,
				business, j.requester); err != nil {
				return result{}, err
			}
		}
	default:
		if _, err = tx.Exec(ctx, `DELETE FROM face_embeddings WHERE business_id=$1 AND customer_id=$2
			AND model_version=$3 AND revoked_at IS NULL`, business, j.customer, input.Version); err != nil {
			return result{}, err
		}
		for _, vector := range vectors {
			if _, err = tx.Exec(ctx, `INSERT INTO face_embeddings(business_id,customer_id,model_version,embedding,enrolled_at)
			VALUES($1,$2,$3,$4::vector,now())`, business, j.customer, input.Version, vector); err != nil {
				return result{}, err
			}
		}
	}
	err = tx.QueryRow(ctx, `UPDATE face_enrollment_jobs SET status=$2,error_code=NULLIF($3,''),finished_at=now()
		WHERE id=$1 RETURNING status,error_code`, jobID, status, errorCode).Scan(&j.Status, &j.Error)
	return result{200, j.job}, err
}
