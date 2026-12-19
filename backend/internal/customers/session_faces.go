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
