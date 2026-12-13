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

	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/config"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/controller"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/infra/mysql"
	"github.com/takkiiiiiiiii/homelab-metadata-api/internal/usecase"
)

func run() error {
	c, e := config.Load()
	if e != nil {
		return e
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: c.Level}))
	slog.SetDefault(log)
	db, e := mysql.Open(c)
	if e != nil {
		return errors.New("database configuration failed")
	}
	defer db.Close()
	repo := mysql.New(db)
	s := usecase.New(repo, repo, repo, repo, c.Reserved)
	srv := http.Server{Addr: c.Address, Handler: controller.Router(s, c.Token, db.PingContext, log), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	log.Info("starting", "address", c.Address, "environment", c.Env)
	select {
	case e = <-done:
		return e
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

func main() {
	if e := run(); e != nil {
		slog.Error("server stopped", "error", e)
		os.Exit(1)
	}
}
