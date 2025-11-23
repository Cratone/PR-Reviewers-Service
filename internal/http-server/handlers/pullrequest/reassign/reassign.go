package reassign

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/render"
	"github.com/go-playground/validator/v10"

	"pr-reviewer-service/internal/http-server/handlers/common"
	"pr-reviewer-service/internal/http-server/handlers/pullrequest"
	resp "pr-reviewer-service/internal/lib/api/response"
	"pr-reviewer-service/internal/lib/logger/sl"
	"pr-reviewer-service/internal/service/reviewer"
	"pr-reviewer-service/internal/storage"
)

type PRReassigner interface {
	ReassignReviewer(ctx context.Context, prID, oldReviewerID string) (storage.PullRequest, string, error)
}

type Request struct {
	PullRequestID string `json:"pull_request_id" validate:"required"`
	OldUserID     string `json:"old_user_id" validate:"required"`
}

type Response struct {
	PR         pullrequest.Payload `json:"pr"`
	ReplacedBy string              `json:"replaced_by"`
}

func New(log *slog.Logger, reassigner PRReassigner) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		const op = "handlers.pullrequest.reassign"

		logger := log.With(
			slog.String("op", op),
			slog.String("request_id", middleware.GetReqID(r.Context())),
		)

		var req Request
		if err := render.DecodeJSON(r.Body, &req); err != nil {
			if errors.Is(err, io.EOF) {
				logger.Warn("empty body")
				render.JSON(w, r, resp.Error("request body is empty"))

				return
			}

			logger.Error("decode body", sl.Err(err))
			render.JSON(w, r, resp.Error("invalid request"))

			return
		}

		if err := validator.New().Struct(req); err != nil {
			logger.Warn("validation failed", sl.Err(err))
			render.JSON(w, r, resp.ValidationError(err.(validator.ValidationErrors)))

			return
		}

		pr, replacedBy, err := reassigner.ReassignReviewer(r.Context(), req.PullRequestID, req.OldUserID)
		if err != nil {
			switch {
			case errors.Is(err, storage.ErrPullRequestNotFound):
				logger.Warn("pr not found", slog.String("pull_request_id", req.PullRequestID))
				common.WriteNotFound(w, r, "pull request not found")
			case errors.Is(err, storage.ErrUserNotFound):
				logger.Warn("user not found", slog.String("user_id", req.OldUserID))
				common.WriteNotFound(w, r, "user not found")
			case errors.Is(err, reviewer.ErrPRMerged):
				logger.Warn("pr merged", slog.String("pull_request_id", req.PullRequestID))
				common.WriteError(w, r, http.StatusConflict, common.CodePRMerged, "cannot reassign on merged pull request")
			case errors.Is(err, storage.ErrReviewerNotAssigned):
				logger.Warn("not assigned", slog.String("user_id", req.OldUserID))
				common.WriteError(w, r, http.StatusConflict, common.CodeNotAssigned, "user is not assigned to this pull request")
			case errors.Is(err, reviewer.ErrNoCandidate):
				logger.Warn("no candidate")
				common.WriteError(w, r, http.StatusConflict, common.CodeNoCandidate, "no active replacement candidate in team")
			default:
				logger.Error("reassign reviewer", sl.Err(err))
				common.WriteInternalError(w, r)
			}

			return
		}

		render.JSON(w, r, Response{PR: pullrequest.Map(pr), ReplacedBy: replacedBy})
	}
}
