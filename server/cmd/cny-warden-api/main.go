package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tomasyang/cny-warden/server/internal/api"
	"github.com/tomasyang/cny-warden/server/internal/app"
	"github.com/tomasyang/cny-warden/server/internal/config"
	"github.com/tomasyang/cny-warden/server/internal/storage"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	store, err := storage.Open(cfg.DatabasePath)
	if err != nil {
		logger.Error("open database", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	service := app.New(cfg, logger, store)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	service.StartBackground(ctx)

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.NewRouter(cfg, service),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      6 * time.Minute,
		IdleTimeout:       90 * time.Second,
	}
	go func() {
		logger.Info("cny-warden backend listening", "addr", cfg.Addr, "database", cfg.DatabasePath, "tushare", cfg.TushareToken != "")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server stopped", "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
}
