package reviewer

import "errors"

var (
	ErrPRMerged    = errors.New("pull request merged")
	ErrNoCandidate = errors.New("no active replacement candidate")
)
