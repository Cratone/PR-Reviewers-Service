package setactive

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
	resp "pr-reviewer-service/internal/lib/api/response"
	"pr-reviewer-service/internal/lib/logger/sl"
	"pr-reviewer-service/internal/storage"
)

type UserStatusSetter interface {
	SetUserActive(ctx context.Context, userID string, isActive bool) (storage.User, error)
}

type Request struct {
	UserID   string `json:"user_id" validate:"required"`
	IsActive bool   `json:"is_active"`
}

type Response struct {
	User UserPayload `json:"user"`
}

type UserPayload struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	TeamName string `json:"team_name"`
	IsActive bool   `json:"is_active"`
}

func New(log *slog.Logger, setter UserStatusSetter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		const op = "handlers.users.setactive"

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

		user, err := setter.SetUserActive(r.Context(), req.UserID, req.IsActive)
		if err != nil {
			switch err {
			case storage.ErrUserNotFound:
				logger.Warn("user not found", slog.String("user_id", req.UserID))
				common.WriteNotFound(w, r, "user not found")
			default:
				logger.Error("set active", sl.Err(err))
				common.WriteInternalError(w, r)
			}

			return
		}

		render.JSON(w, r, Response{User: mapUser(user)})
	}
}

func mapUser(user storage.User) UserPayload {
	return UserPayload{
		UserID:   user.UserID,
		Username: user.Username,
		TeamName: user.TeamName,
		IsActive: user.IsActive,
	}
}
