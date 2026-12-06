package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dinhson22121/qworkflows/internal/app"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	shutdownTimeout = 10 * time.Second
	dotEnvPath      = ".env"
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
	application, err := app.New(cfg)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	application.RunBackground(ctx)
	log.Printf("qworkflows listening on %s", cfg.Addr)
	return web.Serve(ctx, web.NewServer(cfg.Addr, application.Handler), shutdownTimeout)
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
