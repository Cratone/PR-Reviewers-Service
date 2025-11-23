package add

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

type TeamCreator interface {
	AddTeam(ctx context.Context, input storage.TeamCreate) (storage.Team, error)
}

type Request struct {
	TeamName string   `json:"team_name" validate:"required"`
	Members  []Member `json:"members" validate:"required,min=1,dive"`
}

type Member struct {
	UserID   string `json:"user_id" validate:"required"`
	Username string `json:"username" validate:"required"`
	IsActive bool   `json:"is_active"`
}

type Response struct {
	Team TeamPayload `json:"team"`
}

type TeamPayload struct {
	TeamName string          `json:"team_name"`
	Members  []MemberPayload `json:"members"`
}

type MemberPayload struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	IsActive bool   `json:"is_active"`
}

func New(log *slog.Logger, creator TeamCreator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		const op = "handlers.team.add"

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

		input := storage.TeamCreate{TeamName: req.TeamName}
		input.Members = make([]storage.TeamMemberInput, 0, len(req.Members))
		for _, member := range req.Members {
			input.Members = append(input.Members, storage.TeamMemberInput{
				UserID:   member.UserID,
				Username: member.Username,
				IsActive: member.IsActive,
			})
		}

		team, err := creator.AddTeam(r.Context(), input)
		if err != nil {
			switch {
			case errors.Is(err, storage.ErrTeamExists):
				logger.Warn("team exists", slog.String("team", req.TeamName))
				common.WriteError(w, r, http.StatusBadRequest, common.CodeTeamExists, "team already exists")
			default:
				logger.Error("add team", sl.Err(err))
				common.WriteInternalError(w, r)
			}

			return
		}

		render.Status(r, http.StatusCreated)
		render.JSON(w, r, Response{Team: mapTeam(team)})
	}
}

func mapTeam(team storage.Team) TeamPayload {
	members := make([]MemberPayload, 0, len(team.Members))
	for _, member := range team.Members {
		members = append(members, MemberPayload{
			UserID:   member.UserID,
			Username: member.Username,
			IsActive: member.IsActive,
		})
	}

	return TeamPayload{
		TeamName: team.TeamName,
		Members:  members,
	}
}
