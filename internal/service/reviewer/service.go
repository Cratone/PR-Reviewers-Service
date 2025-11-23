package reviewer

import (
	"context"
	"math/rand"
	"time"

	"pr-reviewer-service/internal/storage"
)

type Repository interface {
	CreateTeam(ctx context.Context, input storage.TeamCreate) (storage.Team, error)
	GetTeam(ctx context.Context, teamName string) (storage.Team, error)
	SetUserActive(ctx context.Context, userID string, isActive bool) (storage.User, error)
	GetUser(ctx context.Context, userID string) (storage.User, error)
	ListActiveTeamMembers(ctx context.Context, teamName string, excludeIDs []string) ([]storage.User, error)
	CreatePullRequest(ctx context.Context, input storage.CreatePullRequestInput) (storage.PullRequest, error)
	GetPullRequest(ctx context.Context, prID string) (storage.PullRequest, error)
	MergePullRequest(ctx context.Context, prID string, mergedAt time.Time) (storage.PullRequest, error)
	ReplaceReviewer(ctx context.Context, prID string, oldReviewerID string, newReviewerID string) (storage.PullRequest, error)
	ListUserPullRequests(ctx context.Context, userID string) ([]storage.PullRequestShort, error)
	GetReviewerStats(ctx context.Context) (storage.ReviewerStats, error)
}

type Service struct {
	repo           Repository
	reviewersPerPR int
	rnd            *rand.Rand
}

func New(repo Repository, reviewersPerPR int, rnd *rand.Rand) *Service {
	if reviewersPerPR <= 0 {
		reviewersPerPR = 2
	}

	if rnd == nil {
		rnd = rand.New(rand.NewSource(time.Now().UnixNano()))
	}

	return &Service{repo: repo, reviewersPerPR: reviewersPerPR, rnd: rnd}
}

func (s *Service) AddTeam(ctx context.Context, input storage.TeamCreate) (storage.Team, error) {
	return s.repo.CreateTeam(ctx, input)
}

func (s *Service) GetTeam(ctx context.Context, teamName string) (storage.Team, error) {
	return s.repo.GetTeam(ctx, teamName)
}

func (s *Service) SetUserActive(ctx context.Context, userID string, isActive bool) (storage.User, error) {
	return s.repo.SetUserActive(ctx, userID, isActive)
}

func (s *Service) CreatePullRequest(ctx context.Context, prID, prName, authorID string) (storage.PullRequest, error) {
	author, err := s.repo.GetUser(ctx, authorID)
	if err != nil {
		return storage.PullRequest{}, err
	}

	exclude := []string{author.UserID}

	candidates, err := s.repo.ListActiveTeamMembers(ctx, author.TeamName, exclude)
	if err != nil {
		return storage.PullRequest{}, err
	}

	reviewers := s.pickReviewers(candidates, s.reviewersPerPR)
	reviewerIDs := make([]string, 0, len(reviewers))
	for _, reviewer := range reviewers {
		reviewerIDs = append(reviewerIDs, reviewer.UserID)
	}

	input := storage.CreatePullRequestInput{
		PullRequestID:   prID,
		PullRequestName: prName,
		AuthorID:        author.UserID,
		TeamName:        author.TeamName,
		Reviewers:       reviewerIDs,
	}

	return s.repo.CreatePullRequest(ctx, input)
}

func (s *Service) MergePullRequest(ctx context.Context, prID string) (storage.PullRequest, error) {
	return s.repo.MergePullRequest(ctx, prID, time.Now().UTC())
}

func (s *Service) ReassignReviewer(ctx context.Context, prID, oldReviewerID string) (storage.PullRequest, string, error) {
	pr, err := s.repo.GetPullRequest(ctx, prID)
	if err != nil {
		return storage.PullRequest{}, "", err
	}

	if pr.Status == storage.PRStatusMerged {
		return storage.PullRequest{}, "", ErrPRMerged
	}

	if !contains(pr.AssignedReviewers, oldReviewerID) {
		return storage.PullRequest{}, "", storage.ErrReviewerNotAssigned
	}

	reviewer, err := s.repo.GetUser(ctx, oldReviewerID)
	if err != nil {
		return storage.PullRequest{}, "", err
	}

	exclude := uniqueIDs(append([]string{oldReviewerID, pr.AuthorID}, pr.AssignedReviewers...))

	candidates, err := s.repo.ListActiveTeamMembers(ctx, reviewer.TeamName, exclude)
	if err != nil {
		return storage.PullRequest{}, "", err
	}

	picked := s.pickReviewers(candidates, 1)
	if len(picked) == 0 {
		return storage.PullRequest{}, "", ErrNoCandidate
	}

	replacement := picked[0]

	updatedPR, err := s.repo.ReplaceReviewer(ctx, prID, oldReviewerID, replacement.UserID)
	if err != nil {
		return storage.PullRequest{}, "", err
	}

	return updatedPR, replacement.UserID, nil
}

func (s *Service) ListUserPullRequests(ctx context.Context, userID string) ([]storage.PullRequestShort, error) {
	return s.repo.ListUserPullRequests(ctx, userID)
}

func (s *Service) GetReviewerStats(ctx context.Context) (storage.ReviewerStats, error) {
	return s.repo.GetReviewerStats(ctx)
}

func (s *Service) pickReviewers(candidates []storage.User, limit int) []storage.User {
	if len(candidates) == 0 {
		return nil
	}

	if len(candidates) <= limit {
		cloned := make([]storage.User, len(candidates))
		copy(cloned, candidates)

		return cloned
	}

	cloned := make([]storage.User, len(candidates))
	copy(cloned, candidates)

	s.rnd.Shuffle(len(cloned), func(i, j int) {
		cloned[i], cloned[j] = cloned[j], cloned[i]
	})

	return cloned[:limit]
}

func contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}

	return false
}

func uniqueIDs(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	result := make([]string, 0, len(ids))

	for _, id := range ids {
		if id == "" {
			continue
		}

		if _, ok := seen[id]; ok {
			continue
		}

		seen[id] = struct{}{}
		result = append(result, id)
	}

	return result
}
