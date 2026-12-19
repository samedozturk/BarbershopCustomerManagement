package customers

import (
	"context"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

type sessionKey struct{ business, session int64 }
type sessionFaces struct {
	version string
	vectors []string
	expires time.Time
}

var temporaryFaces = struct {
	sync.Mutex
	entries map[sessionKey]*sessionFaces
}{entries: make(map[sessionKey]*sessionFaces)}

func KeepSessionFaces(business, session int64, version string, vectors []string, expires time.Time) {
	temporaryFaces.Lock()
	defer temporaryFaces.Unlock()
	key := sessionKey{business, session}
	if temporaryFaces.entries[key] != nil || !expires.After(time.Now()) || len(temporaryFaces.entries) >= 1024 {
		return
	}
	entry := &sessionFaces{version, vectors, expires}
	temporaryFaces.entries[key] = entry
	time.AfterFunc(time.Until(expires), func() {
		temporaryFaces.Lock()
		defer temporaryFaces.Unlock()
		if temporaryFaces.entries[key] == entry {
			delete(temporaryFaces.entries, key)
		}
	})
}

func DiscardSessionFaces(business, session int64) {
	temporaryFaces.Lock()
	defer temporaryFaces.Unlock()
	delete(temporaryFaces.entries, sessionKey{business, session})
}

func SaveSessionFaces(ctx context.Context, tx pgx.Tx, business, session, customer int64) (bool, error) {
	temporaryFaces.Lock()
	entry := temporaryFaces.entries[sessionKey{business, session}]
	temporaryFaces.Unlock()
	if entry == nil || !entry.expires.After(time.Now()) {
		return false, nil
	}
	for _, vector := range entry.vectors {
		if _, err := tx.Exec(ctx, `INSERT INTO face_embeddings
			(business_id,customer_id,model_version,embedding,enrolled_at,source_session_id)
			VALUES($1,$2,$3,$4::vector,now(),$5)`, business, customer, entry.version, vector, session); err != nil {
			return false, err
		}
	}
	return len(entry.vectors) > 0, nil
}

func SessionFacesAvailable(business, session int64) bool {
	temporaryFaces.Lock()
	defer temporaryFaces.Unlock()
	entry := temporaryFaces.entries[sessionKey{business, session}]
	return entry != nil && entry.expires.After(time.Now())
}

// LearnConfirmedFace adds at most one new view. Only original enrollment
// samples can vouch for it, so learned views cannot gradually move the anchor.
func LearnConfirmedFace(ctx context.Context, tx pgx.Tx, business, session, customer int64) (bool, error) {
	temporaryFaces.Lock()
	entry := temporaryFaces.entries[sessionKey{business, session}]
	temporaryFaces.Unlock()
	if entry == nil || len(entry.vectors) < 3 || !entry.expires.After(time.Now()) {
		return false, nil
	}
	// resolveCustomer already holds the customer row FOR NO KEY UPDATE.
	var chosen string
	var replace *int64
	var total, learned int
	err := tx.QueryRow(ctx, `WITH profiles AS MATERIALIZED (
        SELECT id,customer_id,embedding,learned FROM face_embeddings
        WHERE business_id=$1 AND model_version=$3 AND revoked_at IS NULL AND vector_dims(embedding)=128
    ), original AS (
        SELECT * FROM profiles WHERE customer_id=$2 AND NOT learned
    ), samples AS (
        SELECT v::vector AS face FROM unnest($4::text[]) AS v
    ), scores AS (
        SELECT face,
        (SELECT min(embedding <=> face) FROM original) AS anchor,
        (SELECT min(embedding <=> face) FROM profiles WHERE customer_id=$2) AS nearest,
        (SELECT min(embedding <=> face) FROM profiles WHERE customer_id<>$2) AS rival
        FROM samples
    )
    SELECT face::text, (SELECT count(*) FROM profiles WHERE customer_id=$2),
        (SELECT count(*) FROM profiles WHERE customer_id=$2 AND learned),
        (SELECT min(id) FROM profiles WHERE customer_id=$2 AND learned)
    FROM scores WHERE nearest>=0.025
      AND NOT EXISTS (SELECT 1 FROM scores WHERE anchor IS NULL OR anchor>0.40 OR rival-anchor<0.10)
      AND NOT EXISTS (SELECT 1 FROM samples a CROSS JOIN samples b WHERE (a.face <=> b.face)>0.55)
      AND NOT EXISTS (SELECT 1 FROM employee_face_embeddings e JOIN business_memberships m
        ON m.business_id=e.business_id AND m.id=e.membership_id CROSS JOIN samples s
        WHERE e.business_id=$1 AND m.removed_at IS NULL AND e.model_version=$3
        AND (e.embedding <=> s.face)<=0.55)
    ORDER BY nearest DESC LIMIT 1`, business, customer, entry.version, entry.vectors).Scan(&chosen, &total, &learned, &replace)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if total >= 5 || learned >= 2 {
		if replace == nil || total > 5 {
			return false, nil
		}
		if _, err = tx.Exec(ctx, `DELETE FROM face_embeddings WHERE business_id=$1 AND customer_id=$2 AND learned AND id=$3`, business, customer, *replace); err != nil {
			return false, err
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO face_embeddings(business_id,customer_id,model_version,embedding,enrolled_at,source_session_id,learned)
        VALUES($1,$2,$3,$4::vector,now(),$5,true)`, business, customer, entry.version, chosen, session)
	return err == nil, err
}
