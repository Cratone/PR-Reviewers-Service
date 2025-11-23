package storage

import "errors"

var (
	ErrTeamExists          = errors.New("team exists")
	ErrTeamNotFound        = errors.New("team not found")
	ErrUserNotFound        = errors.New("user not found")
	ErrPullRequestExists   = errors.New("pull request exists")
	ErrPullRequestNotFound = errors.New("pull request not found")
	ErrReviewerNotAssigned = errors.New("reviewer not assigned")
)
