package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"pr-reviewer-service/internal/config"
	healthHandler "pr-reviewer-service/internal/http-server/handlers/health"
	prCreate "pr-reviewer-service/internal/http-server/handlers/pullrequest/create"
	prMerge "pr-reviewer-service/internal/http-server/handlers/pullrequest/merge"
	prReassign "pr-reviewer-service/internal/http-server/handlers/pullrequest/reassign"
	statsReviewers "pr-reviewer-service/internal/http-server/handlers/stats/reviewers"
	teamAdd "pr-reviewer-service/internal/http-server/handlers/team/add"
	teamGet "pr-reviewer-service/internal/http-server/handlers/team/get"
	userGetReview "pr-reviewer-service/internal/http-server/handlers/users/getreview"
	userSetActive "pr-reviewer-service/internal/http-server/handlers/users/setactive"
	httpLogger "pr-reviewer-service/internal/http-server/middleware/logger"
	"pr-reviewer-service/internal/lib/logger/sl"
	"pr-reviewer-service/internal/service/reviewer"
	"pr-reviewer-service/internal/storage/postgres"
)

func main() {
	cfg := config.MustLoad()

	log := slog.New(
		slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}),
	)

	log.Info("starting reviewer-service",
		slog.String("addr", cfg.HTTPServer.Address),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	store, err := postgres.New(ctx, cfg.Postgres.DSN, cfg.Postgres.MaxConns, cfg.Postgres.RunMigrations)
	if err != nil {
		log.Error("failed to init storage", sl.Err(err))
		os.Exit(1)
	}
	defer store.Close()

	svc := reviewer.New(store, cfg.Assignment.ReviewersPerPR, nil)

	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(httpLogger.New(log))
	router.Use(middleware.Recoverer)

	router.Get("/health", healthHandler.New())
	router.Post("/team/add", teamAdd.New(log, svc))
	router.Get("/team/get", teamGet.New(log, svc))
	router.Post("/users/setIsActive", userSetActive.New(log, svc))
	router.Get("/users/getReview", userGetReview.New(log, svc))
	router.Post("/pullRequest/create", prCreate.New(log, svc))
	router.Post("/pullRequest/merge", prMerge.New(log, svc))
	router.Post("/pullRequest/reassign", prReassign.New(log, svc))
	router.Get("/stats/reviewers", statsReviewers.New(log, svc))

	srv := &http.Server{
		Addr:         cfg.HTTPServer.Address,
		Handler:      router,
		ReadTimeout:  cfg.HTTPServer.Timeout,
		WriteTimeout: cfg.HTTPServer.Timeout,
		IdleTimeout:  cfg.HTTPServer.IdleTimeout,
	}

	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("failed to serve", sl.Err(err))
		}
	}()

	<-done
	log.Info("stopping server")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.HTTPServer.ShutdownTimeout)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("graceful shutdown failed", sl.Err(err))
	}
}
