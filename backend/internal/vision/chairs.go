package vision

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

type chair struct {
	MembershipID int64   `json:"membership_id"`
	Email        string  `json:"email"`
	CameraKey    *string `json:"camera_key"`
	StreamURL    *string `json:"stream_url"`
	Assignment   *string `json:"assignment_id"`
}

const chairQuery = `SELECT m.id,u.email,c.camera_key,c.stream_url,c.assignment_id::text
	FROM business_memberships m JOIN users u ON u.id=m.user_id
	LEFT JOIN service_chairs c ON c.business_id=m.business_id AND c.membership_id=m.id
	WHERE m.business_id=$1 AND m.removed_at IS NULL`

func (h handler) listChairs(_ http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, m member) (result, error) {
	if m.Role != "owner" {
		return result{}, forbidden
	}
	rows, err := tx.Query(r.Context(), chairQuery+" ORDER BY m.id", business)
	if err != nil {
		return result{}, err
	}
	defer rows.Close()
	items := []chair{}
	for rows.Next() {
		var c chair
		if err := rows.Scan(&c.MembershipID, &c.Email, &c.CameraKey, &c.StreamURL, &c.Assignment); err != nil {
			return result{}, err
		}
		items = append(items, c)
	}
	return result{200, items}, rows.Err()
}

func (h handler) changeChair(w http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, m member) (result, error) {
	if m.Role != "owner" {
		return result{}, forbidden
	}
	target := id(r.PathValue("membershipID"))
	if target <= 0 {
		return result{}, badInput
	}
	ctx := r.Context()
	var memberID int64
	// Serialize changes to one member without upgrading the owner's membership lock.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", target); err != nil {
		return result{}, err
	}
	err := tx.QueryRow(ctx, `SELECT id FROM business_memberships WHERE business_id=$1 AND id=$2
		AND removed_at IS NULL FOR SHARE`, business, target).Scan(&memberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return result{}, notFound
	}
	if err != nil {
		return result{}, err
	}
	var current chair
	err = tx.QueryRow(ctx, chairQuery+" AND m.id=$2", business, target).Scan(&current.MembershipID, &current.Email, &current.CameraKey, &current.StreamURL, &current.Assignment)
	if err != nil {
		return result{}, err
	}
	if r.Method == http.MethodDelete {
		requested := r.URL.Query().Get("assignment_id")
		if !uuidPattern.MatchString(requested) {
			return result{}, badInput
		}
		if current.Assignment == nil {
			return result{status: 204}, nil
		}
		if *current.Assignment != requested {
			return result{}, changed
		}
		_, err = tx.Exec(ctx, "DELETE FROM service_chairs WHERE business_id=$1 AND membership_id=$2", business, target)
		return result{status: 204}, err
	}
	var input struct {
		URL        string  `json:"stream_url"`
		Assignment *string `json:"assignment_id"`
	}
	if err := decode(w, r, &input); err != nil {
		return result{}, err
	}
	url, err := h.config.streamURL(input.URL)
	if err != nil {
		return result{}, apiError{400, "invalid_camera_address"}
	}
	if current.StreamURL != nil && *current.StreamURL == url &&
		(input.Assignment == nil || *input.Assignment == *current.Assignment) {
		return result{200, current}, nil
	}
	if (current.Assignment == nil) != (input.Assignment == nil) ||
		(current.Assignment != nil && *current.Assignment != *input.Assignment) {
		return result{}, changed
	}
	err = tx.QueryRow(ctx, `INSERT INTO service_chairs(business_id,membership_id,camera_key,stream_url)
		VALUES($1,$2,gen_random_uuid()::text,$3) ON CONFLICT(business_id,membership_id) DO UPDATE
		SET stream_url=EXCLUDED.stream_url,assignment_id=gen_random_uuid(),updated_at=now()
		RETURNING camera_key,stream_url,assignment_id::text`, business, target, url).Scan(&current.CameraKey, &current.StreamURL, &current.Assignment)
	if uniqueViolation(err) {
		return result{}, apiError{409, "camera_in_use"}
	}
	return result{200, current}, err
}

type assignment struct {
	Membership member
	Key        string `json:"camera_key"`
	ID         string `json:"assignment_id"`
	URL        string `json:"stream_url"`
}

func lockAssignment(ctx context.Context, tx pgx.Tx, business int64, assignmentID string) (assignment, error) {
	var a assignment
	err := tx.QueryRow(ctx, `SELECT m.id,m.role,c.camera_key,c.assignment_id::text,c.stream_url
		FROM service_chairs c JOIN business_memberships m ON m.id=c.membership_id AND m.business_id=c.business_id
		WHERE c.business_id=$1 AND c.assignment_id=$2 AND c.stream_url IS NOT NULL AND m.removed_at IS NULL
		FOR SHARE OF m,c`, business, assignmentID).Scan(&a.Membership.ID, &a.Membership.Role, &a.Key, &a.ID, &a.URL)
	if errors.Is(err, pgx.ErrNoRows) {
		err = changed
	}
	return a, err
}
