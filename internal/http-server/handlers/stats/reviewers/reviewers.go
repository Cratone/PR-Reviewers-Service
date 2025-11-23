package reviewers

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/render"

	"pr-reviewer-service/internal/http-server/handlers/common"
	"pr-reviewer-service/internal/lib/logger/sl"
	"pr-reviewer-service/internal/storage"
)

// StatsProvider describes service capable of returning reviewer stats.
type StatsProvider interface {
	GetReviewerStats(ctx context.Context) (storage.ReviewerStats, error)
}

// Response wraps reviewer statistics grouped by teams.
type Response struct {
	Stats storage.ReviewerStats `json:"stats"`
}

// New returns handler that exposes reviewer stats aggregated by team.
func New(log *slog.Logger, provider StatsProvider) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		const op = "handlers.stats.reviewers"

		logger := log.With(
			slog.String("op", op),
			slog.String("request_id", middleware.GetReqID(r.Context())),
		)

		stats, err := provider.GetReviewerStats(r.Context())
		if err != nil {
			logger.Error("get reviewer stats", sl.Err(err))
			common.WriteInternalError(w, r)

			return
		}

		render.JSON(w, r, Response{Stats: stats})
	}
}
