package vision

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

func replaceEmployeeFaces(ctx context.Context, tx pgx.Tx, business, membership int64, version string, vectors []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM employee_face_embeddings WHERE business_id=$1 AND membership_id=$2`,
		business, membership); err != nil {
		return err
	}
	for _, vector := range vectors {
		if _, err := tx.Exec(ctx, `INSERT INTO employee_face_embeddings(business_id,membership_id,model_version,embedding)
			VALUES($1,$2,$3,$4::vector)`, business, membership, version, vector); err != nil {
			return err
		}
	}
	return nil
}

func (h handler) removeEmployeeFaces(_ http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, m member) (result, error) {
	membership := m.ID
	if subject := r.PathValue("employee"); subject != "me" {
		membership = id(subject)
		if membership < 1 || m.Role != "owner" {
			return result{}, notFound
		}
	}
	ctx := r.Context()
	err := tx.QueryRow(ctx, `SELECT id FROM business_memberships WHERE business_id=$1 AND id=$2 AND removed_at IS NULL FOR UPDATE`,
		business, membership).Scan(&membership)
	if errors.Is(err, pgx.ErrNoRows) {
		return result{}, notFound
	}
	if err != nil {
		return result{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM face_enrollment_jobs WHERE business_id=$1 AND requested_by_membership_id=$2 AND customer_id IS NULL`, business, membership); err != nil {
		return result{}, err
	}
	return result{204, nil}, replaceEmployeeFaces(ctx, tx, business, membership, "", nil)
}

func employeeFaceMatch(ctx context.Context, tx pgx.Tx, business int64, vector, version string) (bool, error) {
	var matched bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM employee_face_embeddings e JOIN business_memberships m ON m.business_id=e.business_id AND m.id=e.membership_id
		WHERE e.business_id=$1 AND e.model_version=$3 AND m.removed_at IS NULL
		AND (e.embedding <=> $2::vector)<=0.45)`, business, vector, version).Scan(&matched)
	return matched, err
}

func (h handler) requestEmployeeFace(_ http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, m member) (result, error) {
	membership := id(r.PathValue("membershipID"))
	if m.Role != "owner" || membership < 1 {
		return result{}, notFound
	}
	tag, err := tx.Exec(r.Context(), `UPDATE business_memberships m SET employee_face_requested_at=now()
		WHERE m.business_id=$1 AND m.id=$2 AND m.removed_at IS NULL AND EXISTS (
			SELECT 1 FROM service_chairs c WHERE c.business_id=m.business_id AND c.membership_id=m.id
			AND c.stream_url IS NOT NULL)`, business, membership)
	if err == nil && tag.RowsAffected() == 0 {
		return result{}, notFound
	}
	return result{204, nil}, err
}

func (h handler) employeeFaceRequest(_ http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, m member) (result, error) {
	var requested bool
	err := tx.QueryRow(r.Context(), `SELECT employee_face_requested_at IS NOT NULL
		FROM business_memberships WHERE business_id=$1 AND id=$2`, business, m.ID).Scan(&requested)
	return result{200, map[string]bool{"requested": requested}}, err
}
