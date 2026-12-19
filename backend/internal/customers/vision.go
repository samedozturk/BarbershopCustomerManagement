package customers

import (
	"context"

	"github.com/jackc/pgx/v5"
)

const visibleCustomer = `c.deleted_at IS NULL AND ($4='owner' OR c.created_by_membership_id=$3 OR EXISTS (
	SELECT 1 FROM visits v WHERE v.business_id=c.business_id AND v.customer_id=c.id
	AND v.employee_membership_id=$3 AND v.cancelled_at IS NULL))`

// LockVisible protects an active customer from deletion while a related record is written.
func LockVisible(ctx context.Context, tx pgx.Tx, business, member int64, role string, customer int64) error {
	return tx.QueryRow(ctx, `SELECT c.id FROM customers c WHERE c.business_id=$1 AND c.id=$2 AND `+
		visibleCustomer+" FOR SHARE", business, customer, member, role).Scan(&customer)
}

// ClosestFaces first materializes vectors compatible with the query.
func ClosestFaces(ctx context.Context, tx pgx.Tx, business, member int64, role, vector, version string) ([]faceCandidate, error) {
	rows, err := tx.Query(ctx, `WITH eligible AS MATERIALIZED (
		SELECT f.customer_id,f.embedding FROM face_embeddings f JOIN customers c
		ON c.business_id=f.business_id AND c.id=f.customer_id
		WHERE f.business_id=$1 AND f.model_version=$5 AND vector_dims(f.embedding)=128
		AND f.revoked_at IS NULL AND COALESCE(f.enrolled_at,f.consented_at) IS NOT NULL AND `+visibleCustomer+`
	) SELECT customer_id,min(embedding <=> $2::vector) AS distance FROM eligible
		GROUP BY customer_id ORDER BY distance,customer_id LIMIT 3`, business, vector, member, role, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var candidates []faceCandidate
	for rows.Next() {
		var c faceCandidate
		if err := rows.Scan(&c.CustomerID, &c.Distance); err != nil {
			return nil, err
		}
		candidates = append(candidates, c)
	}
	return candidates, rows.Err()
}
