package doctor

import (
	"context"
	"errors"
	"io/fs"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	kit "go.letkode.cl/cli-kit/doctor"

	"github.com/letkode/db-anon-dump/internal/config"
	"github.com/letkode/db-anon-dump/internal/msg"
)

// Free space of the folder where Docker keeps its data.
const (
	warnFree  = 5 << 30
	errorFree = 1 << 30
)

// dockerTimeout bounds "docker info", which hangs when the daemon is stuck.
const dockerTimeout = 15 * time.Second

// remoteDocker reports whether DOCKER_HOST points to another machine.
func remoteDocker(host string) bool { return host != "" && !strings.HasPrefix(host, "unix://") }

func gb(b uint64) string { return msg.T("doctor.gb", float64(b)/(1<<30)) }

func checkDocker(ctx context.Context, d Deps, r *kit.Report) {
	ctx, cancel := context.WithTimeout(ctx, dockerTimeout)
	defer cancel()
	out, err := d.Run(ctx, "docker", "info", "--format", "{{.DockerRootDir}}")
	text := strings.TrimSpace(string(out))
	switch {
	case errors.Is(err, exec.ErrNotFound):
		finding(r, kit.StatusError, "docker", msg.T("doctor.docker.missing"), msg.T("doctor.docker.missing.cause"), msg.T("doctor.docker.missing.fix"))
		return
	case err != nil && strings.Contains(strings.ToLower(text), "permission denied"):
		finding(r, kit.StatusError, "docker", msg.T("doctor.docker.permission"), msg.T("doctor.docker.permission.cause"), msg.T("doctor.docker.permission.fix"))
		return
	case err != nil:
		finding(r, kit.StatusError, "docker", msg.T("doctor.docker.down"), text, msg.T("doctor.docker.down.fix"))
		return
	}
	finding(r, kit.StatusOK, "docker", msg.T("doctor.docker.ok"), "", "")
	if text == "" || remoteDocker(d.Getenv("DOCKER_HOST")) {
		return // a remote daemon keeps its data on another machine: this one's disk says nothing
	}
	free, err := d.FreeBytes(text)
	switch {
	case err != nil:
		finding(r, kit.StatusWarn, "docker-space", msg.T("doctor.space.unknown", text), err.Error(), msg.T("doctor.space.unknown.fix"))
	case free < errorFree:
		finding(r, kit.StatusError, "docker-space", msg.T("doctor.space.error", gb(free), text), msg.T("doctor.space.cause"), msg.T("doctor.space.fix"))
	case free < warnFree:
		finding(r, kit.StatusWarn, "docker-space", msg.T("doctor.space.warn", gb(free), text), msg.T("doctor.space.cause"), msg.T("doctor.space.fix"))
	default:
		finding(r, kit.StatusOK, "docker-space", msg.T("doctor.space.ok", gb(free), text), "", "")
	}
}

func loadConfig(path string) (*config.Config, error) { return config.Load(path) }

// checkProject reads the three YAML files. It returns nil when there is no usable config.
func checkProject(o Options, r *kit.Report) *config.Config {
	cfg, err := loadConfig(o.ConfigPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		finding(r, kit.StatusError, "project", msg.T("doctor.project.missing", o.ConfigPath), msg.T("doctor.project.missing.cause"), msg.T("doctor.project.missing.fix"))
		return nil
	case err != nil:
		finding(r, kit.StatusError, "project", msg.T("doctor.project.invalid"), err.Error(), msg.T("doctor.project.invalid.fix"))
		return nil
	}
	problems := cfg.Validate()
	for _, e := range problems {
		finding(r, kit.StatusError, "project", e.Error(), "", msg.T("doctor.project.validate.fix"))
	}
	if len(cfg.Rules) > 0 { // with no rule, the finding below already says it
		for _, w := range cfg.Warnings() {
			finding(r, kit.StatusWarn, "project", w, "", "")
		}
	}
	allSchema := false
	for _, s := range cfg.Tables.SchemaOnly {
		allSchema = allSchema || s == "*"
	}
	switch {
	case len(cfg.Rules) == 0 && !allSchema:
		finding(r, kit.StatusWarn, "project", msg.T("doctor.project.empty", filepath.Base(cfg.ColumnsPath)), msg.T("doctor.project.empty.cause"), msg.T("doctor.project.empty.fix"))
	case len(problems) == 0:
		finding(r, kit.StatusOK, "project", msg.T("doctor.project.ok", filepath.Base(o.ConfigPath)), "", "")
	}
	return cfg
}

// checkPassword looks for the password of the source in the environment or in the .env files. It never
// shows it.
func checkPassword(cfg *config.Config, d Deps, r *kit.Report) {
	if cfg.Source.DumpFile != "" {
		return
	}
	name := cfg.Source.PasswordEnv
	if _, err := d.LoadEnv(cfg.Dir); err != nil {
		finding(r, kit.StatusError, "password", msg.T("doctor.password.envfile"), err.Error(), msg.T("doctor.password.envfile.fix"))
		return
	}
	if d.Getenv(name) == "" {
		finding(r, kit.StatusError, "password", msg.T("doctor.password.missing", name), msg.T("doctor.password.missing.cause"), msg.T("doctor.password.missing.fix", name, cfg.Dir))
		return
	}
	finding(r, kit.StatusOK, "password", msg.T("doctor.password.ok", name), "", "")
}
