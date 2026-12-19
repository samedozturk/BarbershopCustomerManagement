package vision

import (
	"context"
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
	ctx := r.Context()
	if err := advanceEmployeeFace(ctx, tx, business, m.ID, nil); err != nil {
		return result{}, err
	}
	if err := replaceEmployeeFaces(ctx, tx, business, m.ID, "", nil); err != nil {
		return result{}, err
	}
	h.scans.cancelMembership(m.ID)
	return result{204, nil}, nil
}

func advanceEmployeeFace(ctx context.Context, tx pgx.Tx, business, membership int64, version *string) error {
	_, err := tx.Exec(ctx, `UPDATE business_memberships SET employee_face_model=$3,
		employee_face_revision=employee_face_revision+1 WHERE business_id=$1 AND id=$2`, business, membership, version)
	return err
}

type employeeFaceStatus struct {
	Status    string `json:"status"`
	HasRecord bool   `json:"has_record"`
	Revision  int64  `json:"revision"`
}

func readEmployeeFace(ctx context.Context, tx pgx.Tx, business, membership int64) (employeeFaceStatus, error) {
	var state employeeFaceStatus
	var ready bool
	err := tx.QueryRow(ctx, `SELECT employee_face_revision, COALESCE(employee_face_model=$3,false), EXISTS (
		SELECT 1 FROM employee_face_embeddings e WHERE e.business_id=m.business_id AND e.membership_id=m.id
	) FROM business_memberships m WHERE business_id=$1 AND id=$2`, business, membership, modelVersion).
		Scan(&state.Revision, &ready, &state.HasRecord)
	state.Status = "missing"
	if state.HasRecord {
		state.Status = "needs_refresh"
		if ready {
			state.Status = "ready"
		}
	}
	return state, err
}

func (h handler) employeeFaceStatus(_ http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, m member) (result, error) {
	state, err := readEmployeeFace(r.Context(), tx, business, m.ID)
	return result{200, state}, err
}

func employeeFaceMatch(ctx context.Context, tx pgx.Tx, business int64, vector, version string) (bool, error) {
	var matched bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM employee_face_embeddings e JOIN business_memberships m ON m.business_id=e.business_id AND m.id=e.membership_id
		WHERE e.business_id=$1 AND e.model_version=$3 AND m.removed_at IS NULL AND m.employee_face_model=$3
		GROUP BY e.membership_id
		HAVING min(e.embedding <=> $2::vector) <= 0.45
		    OR count(*) FILTER (WHERE (e.embedding <=> $2::vector) <= 0.55) >= 2)`, business, vector, version).Scan(&matched)
	return matched, err
}
