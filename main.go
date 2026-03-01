package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/SimonStiil/ssh-ca/internal/auth"
	"github.com/SimonStiil/ssh-ca/internal/ca"
	"github.com/SimonStiil/ssh-ca/internal/config"
	"github.com/SimonStiil/ssh-ca/internal/handler"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load failed", "err", err)
		os.Exit(1)
	}

	caInstance, err := ca.Load(cfg.CAKeyPath)
	if err != nil {
		slog.Error("CA load failed", "err", err)
		os.Exit(1)
	}

	ctx := context.Background()
	oidcProvider, err := auth.NewProvider(ctx,
		cfg.OIDCIssuer,
		cfg.ClientID,
		cfg.ClientSecret,
		cfg.RedirectURL,
		cfg.RequiredGroup,
	)
	if err != nil {
		slog.Error("OIDC provider init failed", "err", err)
		os.Exit(1)
	}

	h := handler.New(oidcProvider, caInstance, cfg.SessionSecret)

	srv := &http.Server{
		Addr:         cfg.ListenAddr,
		Handler:      h.Routes(),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("starting server", "addr", cfg.ListenAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
