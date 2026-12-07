package infrastructure

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

const (
	defaultExitGrace = 3 * time.Second
	defaultTermGrace = 2 * time.Second
	flagModel        = "--model"
	windowsOS        = "windows"
)

var (
	errMissingBinary  = errors.New("claude binary path is not configured")
	errInvalidWorkDir = errors.New("working directory must be an absolute existing directory")
	modelPattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	argsBeforeModel   = []string{
		"-p",
		"--input-format", "stream-json",
		"--output-format", "stream-json",
		"--verbose",
		"--include-partial-messages",
	}
	argsAfterModel = []string{
		"--permission-mode", "manual",
		"--permission-prompt-tool", "stdio",
		"--setting-sources", "",
		"--strict-mcp-config",
	}
)

type CLILauncher struct {
	Bin string
	Env func() []string

	exitGrace time.Duration
	termGrace time.Duration
	hooks     *sysHooks
}

var _ application.Launcher = (*CLILauncher)(nil)

func (l *CLILauncher) Start(ctx context.Context, spec application.StartSpec) (application.Process, error) {
	if err := checkPlatform(runtime.GOOS); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validateStart(l.Bin, spec); err != nil {
		return nil, err
	}
	cmd := exec.Command(l.Bin, buildArgs(spec.Model)...)
	cmd.Dir = spec.Dir
	cmd.Env = allowlistEnv(l.environ())
	cmd.SysProcAttr = newSysProcAttr()
	proc, err := startCLIProcess(cmd, l.graceConfig(), l.sysHooks())
	if err != nil {
		return nil, err
	}
	return proc, nil
}

func checkPlatform(goos string) error {
	if goos == windowsOS {
		return application.ErrUnsupportedPlatform
	}
	return nil
}

func (l *CLILauncher) environ() []string {
	if l.Env != nil {
		return l.Env()
	}
	return os.Environ()
}

func (l *CLILauncher) graceConfig() graceConfig {
	return graceConfig{
		exit: orDefault(l.exitGrace, defaultExitGrace),
		term: orDefault(l.termGrace, defaultTermGrace),
	}
}

func (l *CLILauncher) sysHooks() sysHooks {
	if l.hooks != nil {
		return *l.hooks
	}
	return defaultSysHooks
}

func orDefault(value, fallback time.Duration) time.Duration {
	if value <= 0 {
		return fallback
	}
	return value
}

func validateStart(bin string, spec application.StartSpec) error {
	if bin == "" {
		return errMissingBinary
	}
	if !modelPattern.MatchString(spec.Model) {
		return application.ErrInvalidModel
	}
	return validateWorkDir(spec.Dir)
}

func validateWorkDir(dir string) error {
	if !filepath.IsAbs(dir) {
		return errInvalidWorkDir
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return errInvalidWorkDir
	}
	return nil
}

func buildArgs(model string) []string {
	return slices.Concat(argsBeforeModel, []string{flagModel, model}, argsAfterModel)
}
