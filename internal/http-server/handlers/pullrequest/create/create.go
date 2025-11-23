package create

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
	"pr-reviewer-service/internal/storage"
)

type PRCreator interface {
	CreatePullRequest(ctx context.Context, prID, prName, authorID string) (storage.PullRequest, error)
}

type Request struct {
	PullRequestID   string `json:"pull_request_id" validate:"required"`
	PullRequestName string `json:"pull_request_name" validate:"required"`
	AuthorID        string `json:"author_id" validate:"required"`
}

type Response struct {
	PR pullrequest.Payload `json:"pr"`
}

func New(log *slog.Logger, creator PRCreator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		const op = "handlers.pullrequest.create"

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

		pr, err := creator.CreatePullRequest(r.Context(), req.PullRequestID, req.PullRequestName, req.AuthorID)
		if err != nil {
			switch {
			case errors.Is(err, storage.ErrUserNotFound):
				logger.Warn("author not found", slog.String("author_id", req.AuthorID))
				common.WriteNotFound(w, r, "author not found")
			case errors.Is(err, storage.ErrPullRequestExists):
				logger.Warn("pr exists", slog.String("pull_request_id", req.PullRequestID))
				common.WriteError(w, r, http.StatusConflict, common.CodePRExists, "pull request already exists")
			default:
				logger.Error("create pull request", sl.Err(err))
				common.WriteInternalError(w, r)
			}

			return
		}

		render.Status(r, http.StatusCreated)
		render.JSON(w, r, Response{PR: pullrequest.Map(pr)})
	}
}
