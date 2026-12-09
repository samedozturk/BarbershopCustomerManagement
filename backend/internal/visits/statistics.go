package visits

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
)

//go:embed statistics.sql
var statisticsSQL string

const inactiveVisitDays = 60

func (h *Handler) Statistics() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}

		current, comparison, ok := statisticsPeriods(r.URL.Query())
		if !ok {
			writeError(w, http.StatusBadRequest, "use YYYY-MM-DD periods of up to 366 days, with comparison ending before or at from")
			return
		}
		page, pageSize, err := parseVisitPagination(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "page must be positive and page_size must be between 1 and 50")
			return
		}

		result, err := h.service.repo.statistics(r.Context(), businessID, userID, current, comparison, page, pageSize)

		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, http.StatusNotFound, "business not found or membership required")
		case err != nil:
			slog.ErrorContext(r.Context(), "visit statistics failed", "business_id", businessID)
			writeError(w, http.StatusInternalServerError, "could not calculate visit statistics")
		default:
			writeJSON(w, http.StatusOK, result)
		}
	})
}

type statisticsPeriod struct {
	from, to time.Time
}

func (r repository) statistics(ctx context.Context, businessID, userID int64, current, comparison statisticsPeriod, page, pageSize int64) (json.RawMessage, error) {
	var result json.RawMessage
	err := r.db.QueryRow(ctx, statisticsSQL, businessID, userID,
		current.from.Format(time.DateOnly), current.to.Format(time.DateOnly),
		comparison.from.Format(time.DateOnly), comparison.to.Format(time.DateOnly),
		page, pageSize, (page-1)*pageSize, inactiveVisitDays).Scan(&result)
	return result, err
}

func statisticsPeriods(query url.Values) (statisticsPeriod, statisticsPeriod, bool) {
	current, ok := parseStatisticsPeriod(query.Get("from"), query.Get("to"))
	if !ok {
		return current, statisticsPeriod{}, false
	}
	if query.Has("compare_from") || query.Has("compare_to") {
		comparison, ok := parseStatisticsPeriod(query.Get("compare_from"), query.Get("compare_to"))
		return current, comparison, ok && !comparison.to.After(current.from)
	}

	days := int(current.to.Sub(current.from) / (24 * time.Hour))
	comparison := statisticsPeriod{from: current.from.AddDate(0, 0, -days), to: current.from}
	return current, comparison, comparison.from.Year() > 0
}

func parseStatisticsPeriod(from, to string) (statisticsPeriod, bool) {
	start, startErr := time.Parse(time.DateOnly, from)
	end, endErr := time.Parse(time.DateOnly, to)
	return statisticsPeriod{from: start, to: end},
		startErr == nil && endErr == nil && start.Year() > 0 &&
			start.Before(end) && !end.After(start.AddDate(0, 0, 366))
}
