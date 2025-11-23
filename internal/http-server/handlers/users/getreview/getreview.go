package getreview

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/render"

	"pr-reviewer-service/internal/http-server/handlers/common"
	resp "pr-reviewer-service/internal/lib/api/response"
	"pr-reviewer-service/internal/lib/logger/sl"
	"pr-reviewer-service/internal/storage"
)

type UserReviewProvider interface {
	ListUserPullRequests(ctx context.Context, userID string) ([]storage.PullRequestShort, error)
}

type PullRequestPayload struct {
	PullRequestID   string `json:"pull_request_id"`
	PullRequestName string `json:"pull_request_name"`
	AuthorID        string `json:"author_id"`
	Status          string `json:"status"`
}

type Response struct {
	UserID       string               `json:"user_id"`
	PullRequests []PullRequestPayload `json:"pull_requests"`
}

func New(log *slog.Logger, provider UserReviewProvider) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		const op = "handlers.users.getreview"

		logger := log.With(
			slog.String("op", op),
			slog.String("request_id", middleware.GetReqID(r.Context())),
		)

		userID := r.URL.Query().Get("user_id")
		if userID == "" {
			logger.Warn("missing user_id")
			render.JSON(w, r, resp.Error("user_id is required"))

			return
		}

		prs, err := provider.ListUserPullRequests(r.Context(), userID)
		if err != nil {
			switch err {
			case storage.ErrUserNotFound:
				logger.Warn("user not found", slog.String("user_id", userID))
				common.WriteNotFound(w, r, "user not found")
			default:
				logger.Error("list pull requests", sl.Err(err))
				common.WriteInternalError(w, r)
			}

			return
		}

		render.JSON(w, r, mapResponse(userID, prs))
	}
}

func mapResponse(userID string, prs []storage.PullRequestShort) Response {
	payload := Response{UserID: userID}
	payload.PullRequests = make([]PullRequestPayload, 0, len(prs))

	for _, pr := range prs {
		payload.PullRequests = append(payload.PullRequests, PullRequestPayload{
			PullRequestID:   pr.PullRequestID,
			PullRequestName: pr.PullRequestName,
			AuthorID:        pr.AuthorID,
			Status:          pr.Status,
		})
	}

	return payload
}
