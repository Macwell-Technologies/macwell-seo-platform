package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/api"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crawler"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/google"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/intelligence"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/keywords"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/logger"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/pagespeed"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/seo"
)

func main() {
	bootstrapAdmin := flag.Bool("bootstrap-admin", false, "Create initial admin user from BOOTSTRAP_ADMIN_* environment variables and exit")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "startup configuration error: %v\n", err)
		os.Exit(1)
	}

	log := logger.New(cfg.LogLevel, cfg.LogFormat)
	log.Info("configuration loaded", "config", cfg)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	sqlDB, err := db.OpenMySQL(ctx, cfg)
	if err != nil {
		log.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer func() {
		if closeErr := sqlDB.Close(); closeErr != nil {
			log.Warn("database close error", "error", closeErr)
		}
	}()

	store := db.NewMySQLStore(sqlDB)

	if *bootstrapAdmin {
		if err := runBootstrapAdmin(ctx, cfg, store, log); err != nil {
			log.Error("bootstrap admin failed", "error", err)
			os.Exit(1)
		}
		return
	}

	googleSvc, gErr := google.NewService(cfg, store, log)
	if gErr != nil {
		log.Warn("google integration service unavailable at startup", "error", gErr)
	}
	crawlSvc := crawler.NewService(store, log)
	auditorSvc := seo.NewAuditor(store)
	kwSvc := keywords.NewEngine(store)
	psiSvc := pagespeed.NewService(cfg, store, log)
	intelSvc := intelligence.NewEngine(store)

	sup := agent.NewSupervisor(agent.Dependencies{
		Config:    cfg,
		Store:     store,
		Log:       log,
		Google:    googleSvc,
		Crawler:   crawlSvc,
		Auditor:   auditorSvc,
		Keywords:  kwSvc,
		PageSpeed: psiSvc,
		Intel:     intelSvc,
	})
	if cfg.AgentEnabled {
		sup.Start(ctx)
		log.Info("persistent autonomous SEO agent started", "worker_id", sup.WorkerID(), "timezone", cfg.AgentTimezone)
	}

	router := api.NewRouterWithSupervisor(cfg, log, store, googleSvc, crawlSvc, psiSvc, intelSvc, sup)
	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.BackendPort),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("starting HTTP server", "port", cfg.BackendPort)
		if serveErr := httpServer.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		log.Info("shutdown signal received")
	case serveErr := <-errCh:
		if serveErr != nil {
			log.Error("server error", "error", serveErr)
			os.Exit(1)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	sup.Shutdown(shutdownCtx)
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	log.Info("server stopped cleanly")
}

func runBootstrapAdmin(ctx context.Context, cfg config.Config, store db.Store, log *slog.Logger) error {
	count, err := store.CountUsers(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		log.Info("users already exist; skipping admin bootstrap", "users_count", count)
		return nil
	}

	email := strings.ToLower(strings.TrimSpace(cfg.BootstrapAdminEmail))
	name := strings.TrimSpace(cfg.BootstrapAdminName)
	pass := cfg.BootstrapAdminPass
	if email == "" || name == "" || pass == "" {
		return errors.New("BOOTSTRAP_ADMIN_EMAIL, BOOTSTRAP_ADMIN_NAME, and BOOTSTRAP_ADMIN_PASSWORD must be set")
	}

	hash, err := auth.HashPassword(pass)
	if err != nil {
		return fmt.Errorf("hash bootstrap password: %w", err)
	}

	user, err := store.CreateUser(ctx, email, name, hash, auth.RoleAdmin)
	if err != nil {
		return err
	}
	_ = store.InsertActivityLog(ctx, &user.ID, nil, "auth.bootstrap_admin", "user", email, "127.0.0.1", "")
	log.Info("bootstrap admin user created", "user_id", user.ID, "email", user.Email)
	return nil
}
