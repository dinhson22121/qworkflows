package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dinhson22121/qworkflows/internal/app"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
)

const (
	readHeaderTimeout = 10 * time.Second
	shutdownTimeout   = 10 * time.Second
	dotEnvPath        = ".env"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	handler, err := app.New(cfg)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: cfg.Addr, Handler: handler, ReadHeaderTimeout: readHeaderTimeout}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	log.Printf("qworkflows listening on %s", cfg.Addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func loadConfig() (config.Config, error) {
	fileValues, err := config.LoadDotEnv(dotEnvPath)
	if err != nil {
		return config.Config{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return config.Config{}, err
	}
	return config.FromEnv(config.Lookup(fileValues, os.Getenv), home)
}
