package vision

import (
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

type liveKey struct {
	business   int64
	assignment string
}

type snapshot struct {
	State    string `json:"state"`
	Seconds  int64  `json:"seconds"`
	received time.Time
}

type liveStore struct {
	mu      sync.Mutex
	entries map[liveKey]snapshot
	sweep   time.Time
}

const freshFor = 10 * time.Second

func (l *liveStore) put(key liveKey, s snapshot) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.entries == nil {
		l.entries = make(map[liveKey]snapshot)
	}
	if time.Since(l.sweep) > freshFor {
		for k, v := range l.entries {
			if time.Since(v.received) > freshFor {
				delete(l.entries, k)
			}
		}
		l.sweep = time.Now()
	}
	l.entries[key] = s
}

func (l *liveStore) get(key liveKey) snapshot {
	l.mu.Lock()
	defer l.mu.Unlock()
	v, ok := l.entries[key]
	if !ok || time.Since(v.received) > freshFor {
		return snapshot{State: "offline"}
	}
	return v
}

func (h handler) updateStatus(w http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, _ member) (result, error) {
	if h.scans == nil {
		return result{}, apiError{503, "vision_unavailable"}
	}
	var input struct {
		Assignment string `json:"assignment_id"`
		snapshot
	}
	if decode(w, r, &input) != nil || !uuidPattern.MatchString(input.Assignment) || input.Seconds < 0 {
		return result{}, badInput
	}
	switch input.State {
	case "active", "break", "obscured":
	case "offline", "empty", "unknown", "starting", "arming":
		if input.Seconds != 0 {
			return result{}, badInput
		}
	default:
		return result{}, badInput
	}
	if _, err := lockAssignment(r.Context(), tx, business, input.Assignment); err != nil {
		return result{}, err
	}
	input.received = time.Now()
	h.scans.live.put(liveKey{business, input.Assignment}, input.snapshot)
	return result{200, map[string]bool{"accepted": true}}, nil
}

func (h handler) chairStatus(w http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, m member) (result, error) {
	w.Header().Set("Cache-Control", "no-store")
	type chair struct {
		Membership int64  `json:"membership_id"`
		Email      string `json:"email"`
		snapshot
	}
	chairs := []chair{}
	rows, err := tx.Query(r.Context(), `SELECT m.id,u.email,c.assignment_id::text FROM service_chairs c
    JOIN business_memberships m ON m.business_id=c.business_id AND m.id=c.membership_id
    JOIN users u ON u.id=m.user_id
    WHERE c.business_id=$1 AND m.removed_at IS NULL AND c.stream_url IS NOT NULL
    AND ($2='owner' OR m.id=$3) ORDER BY m.id`, business, m.Role, m.ID)
	if err != nil {
		return result{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var item chair
		var assignment string
		if err = rows.Scan(&item.Membership, &item.Email, &assignment); err != nil {
			return result{}, err
		}
		item.State = "offline"
		if h.scans != nil {
			item.snapshot = h.scans.live.get(liveKey{business, assignment})
		}
		chairs = append(chairs, item)
	}
	if err = rows.Err(); err != nil {
		return result{}, err
	}
	var reviewed, falseDetections, suggested, corrected int
	err = tx.QueryRow(r.Context(), `SELECT count(false_detection), count(*) FILTER(WHERE false_detection),
        count(suggestion_accepted), count(*) FILTER(WHERE suggestion_accepted=false)
        FROM service_sessions WHERE business_id=$1 AND event_id IS NOT NULL
        AND ($2='owner' OR assigned_membership_id=$3)
        AND status IN ('confirmed','dismissed') AND merged_into_session_id IS NULL
        AND reviewed_at>=now()-interval '7 days'`, business, m.Role, m.ID).Scan(&reviewed, &falseDetections, &suggested, &corrected)
	return result{200, map[string]any{"chairs": chairs, "reviewed": reviewed, "false_detections": falseDetections, "suggested": suggested, "corrected": corrected}}, err
}
