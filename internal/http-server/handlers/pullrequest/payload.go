package pullrequest

import (
	"time"

	"pr-reviewer-service/internal/storage"
)

type Payload struct {
	PullRequestID     string     `json:"pull_request_id"`
	PullRequestName   string     `json:"pull_request_name"`
	AuthorID          string     `json:"author_id"`
	Status            string     `json:"status"`
	AssignedReviewers []string   `json:"assigned_reviewers"`
	CreatedAt         *time.Time `json:"createdAt,omitempty"`
	MergedAt          *time.Time `json:"mergedAt,omitempty"`
}

func Map(pr storage.PullRequest) Payload {
	payload := Payload{
		PullRequestID:     pr.PullRequestID,
		PullRequestName:   pr.PullRequestName,
		AuthorID:          pr.AuthorID,
		Status:            pr.Status,
		AssignedReviewers: append([]string(nil), pr.AssignedReviewers...),
	}

	if !pr.CreatedAt.IsZero() {
		ts := pr.CreatedAt
		payload.CreatedAt = &ts
	}

	if pr.MergedAt != nil {
		payload.MergedAt = pr.MergedAt
	}

	return payload
}
