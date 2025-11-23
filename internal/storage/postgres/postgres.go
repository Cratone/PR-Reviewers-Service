package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"pr-reviewer-service/internal/storage"
)

type Storage struct {
	pool *pgxpool.Pool
}

type execQuerier interface {
	Exec(ctx context.Context, sql string, args ...interface{}) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...interface{}) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
}

func New(ctx context.Context, dsn string, maxConns int32, runMigrations bool) (*Storage, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse postgres dsn: %w", err)
	}

	if maxConns > 0 {
		cfg.MaxConns = maxConns
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}

	s := &Storage{pool: pool}

	if runMigrations {
		if err := s.runMigrations(ctx); err != nil {
			pool.Close()
			return nil, err
		}
	}

	return s, nil
}

func (s *Storage) Close() {
	if s == nil {
		return
	}

	s.pool.Close()
}

func (s *Storage) CreateTeam(ctx context.Context, input storage.TeamCreate) (storage.Team, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return storage.Team{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `INSERT INTO teams (team_name) VALUES ($1)`, input.TeamName); err != nil {
		if isUniqueViolation(err) {
			return storage.Team{}, storage.ErrTeamExists
		}

		return storage.Team{}, fmt.Errorf("insert team: %w", err)
	}

	for _, member := range input.Members {
		if _, err := tx.Exec(ctx, `
            INSERT INTO users (user_id, username, team_name, is_active)
            VALUES ($1, $2, $3, $4)
            ON CONFLICT (user_id) DO UPDATE SET
                username = EXCLUDED.username,
                team_name = EXCLUDED.team_name,
                is_active = EXCLUDED.is_active,
                updated_at = NOW()
        `, member.UserID, member.Username, input.TeamName, member.IsActive); err != nil {
			return storage.Team{}, fmt.Errorf("upsert user %s: %w", member.UserID, err)
		}
	}

	team, err := s.getTeam(ctx, tx, input.TeamName)
	if err != nil {
		return storage.Team{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return storage.Team{}, fmt.Errorf("commit tx: %w", err)
	}

	return team, nil
}

func (s *Storage) GetTeam(ctx context.Context, teamName string) (storage.Team, error) {
	return s.getTeam(ctx, s.pool, teamName)
}

func (s *Storage) SetUserActive(ctx context.Context, userID string, isActive bool) (storage.User, error) {
	row := s.pool.QueryRow(ctx, `
        UPDATE users
        SET is_active = $2,
            updated_at = NOW()
        WHERE user_id = $1
        RETURNING user_id, username, team_name, is_active
    `, userID, isActive)

	var user storage.User
	if err := row.Scan(&user.UserID, &user.Username, &user.TeamName, &user.IsActive); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return storage.User{}, storage.ErrUserNotFound
		}

		return storage.User{}, fmt.Errorf("set user active: %w", err)
	}

	return user, nil
}

func (s *Storage) GetUser(ctx context.Context, userID string) (storage.User, error) {
	row := s.pool.QueryRow(ctx, `
        SELECT user_id, username, team_name, is_active
        FROM users
        WHERE user_id = $1
    `, userID)

	var user storage.User
	if err := row.Scan(&user.UserID, &user.Username, &user.TeamName, &user.IsActive); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return storage.User{}, storage.ErrUserNotFound
		}

		return storage.User{}, fmt.Errorf("get user: %w", err)
	}

	return user, nil
}

func (s *Storage) ListActiveTeamMembers(ctx context.Context, teamName string, excludeIDs []string) ([]storage.User, error) {
	if excludeIDs == nil {
		excludeIDs = []string{}
	}

	rows, err := s.pool.Query(ctx, `
        SELECT user_id, username, team_name, is_active
        FROM users
        WHERE team_name = $1
          AND is_active = TRUE
          AND NOT (user_id = ANY($2))
        ORDER BY user_id
    `, teamName, excludeIDs)
	if err != nil {
		return nil, fmt.Errorf("list active members: %w", err)
	}
	defer rows.Close()

	var users []storage.User

	for rows.Next() {
		var user storage.User
		if err := rows.Scan(&user.UserID, &user.Username, &user.TeamName, &user.IsActive); err != nil {
			return nil, fmt.Errorf("scan active member: %w", err)
		}

		users = append(users, user)
	}

	return users, nil
}

func (s *Storage) CreatePullRequest(ctx context.Context, input storage.CreatePullRequestInput) (storage.PullRequest, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return storage.PullRequest{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
        INSERT INTO pull_requests (
            pull_request_id,
            pull_request_name,
            author_id,
            team_name,
            status
        ) VALUES ($1, $2, $3, $4, $5)
    `, input.PullRequestID, input.PullRequestName, input.AuthorID, input.TeamName, storage.PRStatusOpen); err != nil {
		if isUniqueViolation(err) {
			return storage.PullRequest{}, storage.ErrPullRequestExists
		}

		return storage.PullRequest{}, fmt.Errorf("insert pull request: %w", err)
	}

	for _, reviewerID := range input.Reviewers {
		if _, err := tx.Exec(ctx, `
            INSERT INTO pull_request_reviewers (pull_request_id, reviewer_id)
            VALUES ($1, $2)
        `, input.PullRequestID, reviewerID); err != nil {
			return storage.PullRequest{}, fmt.Errorf("insert reviewer %s: %w", reviewerID, err)
		}
	}

	pr, err := s.getPullRequest(ctx, tx, input.PullRequestID)
	if err != nil {
		return storage.PullRequest{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return storage.PullRequest{}, fmt.Errorf("commit tx: %w", err)
	}

	return pr, nil
}

func (s *Storage) GetPullRequest(ctx context.Context, prID string) (storage.PullRequest, error) {
	return s.getPullRequest(ctx, s.pool, prID)
}

func (s *Storage) MergePullRequest(ctx context.Context, prID string, mergedAt time.Time) (storage.PullRequest, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return storage.PullRequest{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	row := tx.QueryRow(ctx, `
        UPDATE pull_requests
        SET status = $2,
            merged_at = COALESCE(merged_at, $3)
        WHERE pull_request_id = $1
        RETURNING pull_request_id
    `, prID, storage.PRStatusMerged, mergedAt)

	var updatedID string
	if err := row.Scan(&updatedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return storage.PullRequest{}, storage.ErrPullRequestNotFound
		}

		return storage.PullRequest{}, fmt.Errorf("merge pull request: %w", err)
	}

	pr, err := s.getPullRequest(ctx, tx, updatedID)
	if err != nil {
		return storage.PullRequest{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return storage.PullRequest{}, fmt.Errorf("commit tx: %w", err)
	}

	return pr, nil
}

func (s *Storage) ReplaceReviewer(ctx context.Context, prID, oldReviewerID, newReviewerID string) (storage.PullRequest, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return storage.PullRequest{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
        DELETE FROM pull_request_reviewers
        WHERE pull_request_id = $1 AND reviewer_id = $2
    `, prID, oldReviewerID)
	if err != nil {
		return storage.PullRequest{}, fmt.Errorf("delete reviewer: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return storage.PullRequest{}, storage.ErrReviewerNotAssigned
	}

	if _, err := tx.Exec(ctx, `
        INSERT INTO pull_request_reviewers (pull_request_id, reviewer_id)
        VALUES ($1, $2)
    `, prID, newReviewerID); err != nil {
		if isUniqueViolation(err) {
			return storage.PullRequest{}, storage.ErrReviewerNotAssigned
		}

		return storage.PullRequest{}, fmt.Errorf("insert replacement reviewer: %w", err)
	}

	pr, err := s.getPullRequest(ctx, tx, prID)
	if err != nil {
		return storage.PullRequest{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return storage.PullRequest{}, fmt.Errorf("commit tx: %w", err)
	}

	return pr, nil
}

func (s *Storage) ListUserPullRequests(ctx context.Context, userID string) ([]storage.PullRequestShort, error) {
	exists, err := s.userExists(ctx, userID)
	if err != nil {
		return nil, err
	}

	if !exists {
		return nil, storage.ErrUserNotFound
	}

	rows, err := s.pool.Query(ctx, `
        SELECT pr.pull_request_id, pr.pull_request_name, pr.author_id, pr.status
        FROM pull_requests pr
        JOIN pull_request_reviewers prr ON prr.pull_request_id = pr.pull_request_id
        WHERE prr.reviewer_id = $1
        ORDER BY pr.created_at DESC
    `, userID)
	if err != nil {
		return nil, fmt.Errorf("list user pull requests: %w", err)
	}
	defer rows.Close()

	var prs []storage.PullRequestShort
	for rows.Next() {
		var pr storage.PullRequestShort
		if err := rows.Scan(&pr.PullRequestID, &pr.PullRequestName, &pr.AuthorID, &pr.Status); err != nil {
			return nil, fmt.Errorf("scan pull request: %w", err)
		}

		prs = append(prs, pr)
	}

	return prs, nil
}

func (s *Storage) GetReviewerStats(ctx context.Context) (storage.ReviewerStats, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.team_name, prr.reviewer_id, COUNT(*) AS assigned_count
		FROM pull_request_reviewers prr
		JOIN users u ON u.user_id = prr.reviewer_id
		GROUP BY u.team_name, prr.reviewer_id
		ORDER BY u.team_name, prr.reviewer_id
	`)
	if err != nil {
		return nil, fmt.Errorf("query reviewer stats: %w", err)
	}
	defer rows.Close()

	stats := make(storage.ReviewerStats)

	for rows.Next() {
		var teamName string
		var reviewerID string
		var count int

		if err := rows.Scan(&teamName, &reviewerID, &count); err != nil {
			return nil, fmt.Errorf("scan reviewer stats: %w", err)
		}

		if _, ok := stats[teamName]; !ok {
			stats[teamName] = make(map[string]int)
		}

		stats[teamName][reviewerID] = count
	}

	return stats, nil
}

func (s *Storage) runMigrations(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS teams (
            team_name TEXT PRIMARY KEY,
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )`,
		`CREATE TABLE IF NOT EXISTS users (
            user_id TEXT PRIMARY KEY,
            username TEXT NOT NULL,
            team_name TEXT NOT NULL REFERENCES teams(team_name),
            is_active BOOLEAN NOT NULL DEFAULT TRUE,
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )`,
		`CREATE TABLE IF NOT EXISTS pull_requests (
            pull_request_id TEXT PRIMARY KEY,
            pull_request_name TEXT NOT NULL,
            author_id TEXT NOT NULL REFERENCES users(user_id),
            team_name TEXT NOT NULL REFERENCES teams(team_name),
            status TEXT NOT NULL,
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            merged_at TIMESTAMPTZ NULL
        )`,
		`CREATE TABLE IF NOT EXISTS pull_request_reviewers (
            pull_request_id TEXT NOT NULL REFERENCES pull_requests(pull_request_id) ON DELETE CASCADE,
            reviewer_id TEXT NOT NULL REFERENCES users(user_id),
            assigned_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            PRIMARY KEY (pull_request_id, reviewer_id)
        )`,
	}

	for _, stmt := range stmts {
		if _, err := s.pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("apply migration: %w", err)
		}
	}

	return nil
}

func (s *Storage) getTeam(ctx context.Context, q execQuerier, teamName string) (storage.Team, error) {
	rows, err := q.Query(ctx, `
        SELECT user_id, username, team_name, is_active
        FROM users
        WHERE team_name = $1
        ORDER BY user_id
    `, teamName)
	if err != nil {
		return storage.Team{}, fmt.Errorf("query team members: %w", err)
	}
	defer rows.Close()

	members := make([]storage.User, 0)
	for rows.Next() {
		var user storage.User
		if err := rows.Scan(&user.UserID, &user.Username, &user.TeamName, &user.IsActive); err != nil {
			return storage.Team{}, fmt.Errorf("scan team member: %w", err)
		}
		members = append(members, user)
	}

	if len(members) == 0 {
		return storage.Team{}, storage.ErrTeamNotFound
	}

	return storage.Team{
		TeamName: teamName,
		Members:  members,
	}, nil
}

func (s *Storage) getPullRequest(ctx context.Context, q execQuerier, prID string) (storage.PullRequest, error) {
	row := q.QueryRow(ctx, `
        SELECT pull_request_id, pull_request_name, author_id, team_name, status, created_at, merged_at
        FROM pull_requests
        WHERE pull_request_id = $1
    `, prID)

	var pr storage.PullRequest
	if err := row.Scan(&pr.PullRequestID, &pr.PullRequestName, &pr.AuthorID, &pr.TeamName, &pr.Status, &pr.CreatedAt, &pr.MergedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return storage.PullRequest{}, storage.ErrPullRequestNotFound
		}

		return storage.PullRequest{}, fmt.Errorf("get pull request: %w", err)
	}

	reviewers, err := s.listReviewers(ctx, q, prID)
	if err != nil {
		return storage.PullRequest{}, err
	}

	pr.AssignedReviewers = reviewers

	return pr, nil
}

func (s *Storage) listReviewers(ctx context.Context, q execQuerier, prID string) ([]string, error) {
	rows, err := q.Query(ctx, `
        SELECT reviewer_id
        FROM pull_request_reviewers
        WHERE pull_request_id = $1
        ORDER BY assigned_at, reviewer_id
    `, prID)
	if err != nil {
		return nil, fmt.Errorf("query reviewers: %w", err)
	}
	defer rows.Close()

	var reviewers []string
	for rows.Next() {
		var reviewerID string
		if err := rows.Scan(&reviewerID); err != nil {
			return nil, fmt.Errorf("scan reviewer: %w", err)
		}
		reviewers = append(reviewers, reviewerID)
	}

	return reviewers, nil
}

func (s *Storage) userExists(ctx context.Context, userID string) (bool, error) {
	row := s.pool.QueryRow(ctx, `SELECT 1 FROM users WHERE user_id = $1`, userID)
	var dummy int
	if err := row.Scan(&dummy); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}

		return false, fmt.Errorf("check user exists: %w", err)
	}

	return true, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}

	return false
}
