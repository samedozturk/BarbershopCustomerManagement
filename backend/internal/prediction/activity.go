package prediction

import (
	_ "embed"
	"net/http"
	"strconv"

	"barbershop/internal/platform/database"
)

//go:embed activity.sql
var activityQuery string

func Activity(db *database.DB) http.Handler {
	return readResult(db, "daily activity", activityQuery, func(r *http.Request) ([]any, bool) {
		raw := r.URL.Query().Get("history_days")
		if raw == "" {
			return []any{7}, true
		}
		days, err := strconv.Atoi(raw)
		return []any{days}, err == nil && (days == 7 || days == 30)
	})
}
