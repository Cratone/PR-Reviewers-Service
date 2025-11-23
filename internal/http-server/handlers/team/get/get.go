package get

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

type TeamProvider interface {
	GetTeam(ctx context.Context, teamName string) (storage.Team, error)
}

type MemberPayload struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	IsActive bool   `json:"is_active"`
}

type TeamPayload struct {
	TeamName string          `json:"team_name"`
	Members  []MemberPayload `json:"members"`
}

func New(log *slog.Logger, provider TeamProvider) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		const op = "handlers.team.get"

		logger := log.With(
			slog.String("op", op),
			slog.String("request_id", middleware.GetReqID(r.Context())),
		)

		teamName := r.URL.Query().Get("team_name")
		if teamName == "" {
			logger.Warn("missing team_name")
			render.JSON(w, r, resp.Error("team_name is required"))

			return
		}

		team, err := provider.GetTeam(r.Context(), teamName)
		if err != nil {
			switch err {
			case storage.ErrTeamNotFound:
				logger.Warn("team not found", slog.String("team", teamName))
				common.WriteNotFound(w, r, "team not found")
			default:
				logger.Error("get team", sl.Err(err))
				common.WriteInternalError(w, r)
			}

			return
		}

		render.JSON(w, r, mapTeam(team))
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
