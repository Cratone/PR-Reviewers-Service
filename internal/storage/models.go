package storage

import "time"

const (
	PRStatusOpen   = "OPEN"
	PRStatusMerged = "MERGED"
)

type Team struct {
	TeamName string
	Members  []User
}

type User struct {
	UserID   string
	Username string
	TeamName string
	IsActive bool
}

type PullRequest struct {
	PullRequestID     string
	PullRequestName   string
	AuthorID          string
	TeamName          string
	Status            string
	AssignedReviewers []string
	CreatedAt         time.Time
	MergedAt          *time.Time
}

type PullRequestShort struct {
	PullRequestID   string
	PullRequestName string
	AuthorID        string
	Status          string
}

type TeamMemberInput struct {
	UserID   string
	Username string
	IsActive bool
}

type TeamCreate struct {
	TeamName string
	Members  []TeamMemberInput
}

type CreatePullRequestInput struct {
	PullRequestID   string
	PullRequestName string
	AuthorID        string
	TeamName        string
	Reviewers       []string
}

type ReviewerStats map[string]map[string]int
