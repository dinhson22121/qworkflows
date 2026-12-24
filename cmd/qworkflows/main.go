package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/dinhson22121/qworkflows/internal/app"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	shutdownTimeout       = 10 * time.Second
	backgroundStopTimeout = 15 * time.Second
	exitUsage             = 2

	usage = `Usage: qworkflows [command]

Commands:
  serve       start the dashboard (default)
  init        create the settings file ~/.qworkflows/env
  statusline  save the usage limits that Claude Code sends to its status line
  version     print the version
  help        print this text
`
)

var version = ""

func main() {
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	switch command {
	case "serve":
		exitOn(run())
	case "init":
		exitOn(runInit(os.Stdout))
	case "statusline":
		if err := runStatusLine(); err != nil {
			fmt.Fprintln(os.Stderr, "qworkflows statusline:", err)
		}
	case "version", "--version":
		fmt.Println(currentVersion())
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", command, usage)
		os.Exit(exitUsage)
	}
}

func exitOn(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func currentVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "unknown"
}

func runInit(out io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path, err := config.WriteEnvFile(home)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, `Created %s

Fill in these values, then run: qworkflows
  GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET  OAuth client of type "Web application"
                                          https://console.cloud.google.com/apis/credentials
                                          redirect URI: http://127.0.0.1:8090/auth/google/callback
  QW_ALLOWED_EMAILS                       Google accounts that may sign in, separated by commas
  QW_LEAD_PROJECTS                        optional: folders where you may start a lead, separated by commas
`, path)
	return err
}

func run() error {
	web.SetBuildVersion(currentVersion())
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
	waitBackground := application.RunBackground(ctx)
	log.Printf("qworkflows %s listening on %s", currentVersion(), cfg.BaseURL)
	serveErr := web.Serve(ctx, web.NewServer(cfg.Addr, application.Handler), shutdownTimeout)
	stop()
	if !waitBackground(backgroundStopTimeout) {
		log.Printf("background tasks did not stop within %s", backgroundStopTimeout)
	}
	return serveErr
}

// runStatusLine does not read .env, because Claude Code starts it in the folder of the session.
func runStatusLine() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return app.RunStatusLine(os.Stdin, os.Stdout, config.LimitsFile(os.Getenv, home))
}

func loadConfig() (config.Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return config.Config{}, err
	}
	workDir, err := os.Getwd()
	if err != nil {
		return config.Config{}, err
	}
	path, err := config.FindEnvFile(workDir, home)
	if err != nil {
		return config.Config{}, err
	}
	log.Printf("settings file: %s", path)
	if config.ReadableByOthers(path) {
		log.Printf("warning: settings file %s is readable by other users; run chmod 600 %s", path, path)
	}
	fileValues, err := config.LoadDotEnv(path)
	if err != nil {
		return config.Config{}, err
	}
	cfg, err := config.FromEnv(config.Lookup(fileValues, os.Getenv), home)
	if err != nil {
		return config.Config{}, fmt.Errorf("%w\nsettings file: %s (create it with: qworkflows init)", err, path)
	}
	return cfg, nil
}
