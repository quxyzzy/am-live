package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/Quxyzzy/am-live/internal/api"
	"github.com/Quxyzzy/am-live/internal/config"
	"github.com/Quxyzzy/am-live/internal/gtfs"
	"github.com/Quxyzzy/am-live/internal/store"
	webassets "github.com/Quxyzzy/am-live/web"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	client := &http.Client{Timeout: cfg.RequestTimeout}
	staticLoader := gtfs.NewStaticLoader(client, cfg.StaticGTFSURL, cfg.UserAgent)
	snapshotStore := store.NewSnapshotStore()
	refresher := store.NewRefresher(cfg, client, staticLoader, snapshotStore, logger)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	go refresher.Run(ctx)

	server := &http.Server{
		Addr:    cfg.ListenAddr,
		Handler: api.New(snapshotStore, webassets.FS).Handler(),
	}

	go func() {
		<-ctx.Done()
		_ = server.Shutdown(context.Background())
	}()

	logger.Info("starting am-live", "addr", cfg.ListenAddr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("server exited", "error", err)
		os.Exit(1)
	}
}
