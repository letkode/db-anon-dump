package doctor

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	kit "github.com/letkode/go-cli-kit/doctor"
)

const GB = 1 << 30

// deps are fake: docker answers with out/err and the folder has free bytes.
func deps(out string, err error, free uint64, freeErr error) Deps {
	return Deps{
		Getenv:    func(string) string { return "" },
		Run:       func(context.Context, string, ...string) ([]byte, error) { return []byte(out), err },
		FreeBytes: func(string) (uint64, error) { return free, freeErr },
		LoadEnv:   func(string) ([]string, error) { return nil, nil },
	}
}

func find(r *kit.Report, check string) *kit.Finding {
	for i := range r.Findings {
		if r.Findings[i].Check == check {
			return &r.Findings[i]
		}
	}
	return nil
}

func TestDockerMissing(t *testing.T) {
	r := &kit.Report{}
	checkDocker(context.Background(), deps("", exec.ErrNotFound, 0, nil), r)
	f := find(r, "docker")
	if f == nil || f.Status != kit.StatusError || f.Cause == "" || f.Fix == "" {
		t.Errorf("finding = %+v", f)
	}
}

func TestDockerPermissionDenied(t *testing.T) {
	r := &kit.Report{}
	out := "permission denied while trying to connect to the Docker daemon socket"
	checkDocker(context.Background(), deps(out, errors.New("exit 1"), 0, nil), r)
	f := find(r, "docker")
	if f == nil || f.Status != kit.StatusError || !strings.Contains(f.Fix, "usermod -aG docker") || strings.Contains(f.Fix, "sudo dbanondump") {
		t.Errorf("finding = %+v", f)
	}
}

func TestDockerSpace(t *testing.T) {
	for name, tt := range map[string]struct {
		free   uint64
		err    error
		status kit.Status
	}{
		"plenty":     {10 * GB, nil, kit.StatusOK},
		"low":        {3 * GB, nil, kit.StatusWarn},
		"very low":   {GB / 2, nil, kit.StatusError},
		"unreadable": {0, errors.New("no access"), kit.StatusWarn},
	} {
		r := &kit.Report{}
		checkDocker(context.Background(), deps("/var/lib/docker\n", nil, tt.free, tt.err), r)
		if f := find(r, "docker-space"); f == nil || f.Status != tt.status {
			t.Errorf("%s: finding = %+v", name, f)
		}
		if find(r, "docker") == nil || find(r, "docker").Status != kit.StatusOK {
			t.Errorf("%s: docker itself should be OK", name)
		}
	}
}

// project writes config.yaml, columns.yaml and, optionally, .env in a new folder.
func project(t *testing.T, config, columns, env string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"config.yaml": config, "columns.yaml": columns, ".env": env} {
		if content != "" {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return filepath.Join(dir, "config.yaml")
}

const goodConfig = "version: 1\nengine: mysql\nsource: {host: db.example.com, user: reader, database: app}\ntables: {include: [\"*\"]}\n"
const goodColumns = "users:\n  email: \"concat('u', id, '@example.com')\"\n"

func TestProjectMissingConfig(t *testing.T) {
	r := &kit.Report{}
	cfg := checkProject(Options{ConfigPath: filepath.Join(t.TempDir(), "config.yaml")}, r)
	f := find(r, "project")
	if cfg != nil || f == nil || f.Status != kit.StatusError || !strings.Contains(f.Message, "config.yaml") || !strings.Contains(f.Fix, "dbanondump init") {
		t.Errorf("cfg %v, finding %+v", cfg, f)
	}
}

func TestProjectInvalid(t *testing.T) {
	r := &kit.Report{}
	cfg := checkProject(Options{ConfigPath: project(t, "version: 2\nengine: oracle\nsource: {host: h, user: u, database: d}\n", goodColumns, "")}, r)
	if cfg == nil {
		t.Fatal("the config should load")
	}
	n := 0
	for _, f := range r.Findings {
		if f.Check == "project" && f.Status == kit.StatusError {
			n++
		}
	}
	if n < 2 {
		t.Errorf("want one ERROR per problem, got %d: %+v", n, r.Findings)
	}
}

func TestProjectEmptyColumns(t *testing.T) {
	r := &kit.Report{}
	checkProject(Options{ConfigPath: project(t, goodConfig, "# nothing yet\n", "")}, r)
	var warn *kit.Finding
	for i := range r.Findings {
		if r.Findings[i].Status == kit.StatusWarn && strings.Contains(r.Findings[i].Message+r.Findings[i].Cause, "--allow-empty") {
			warn = &r.Findings[i]
		}
	}
	if warn == nil {
		t.Errorf("no WARN about --allow-empty: %+v", r.Findings)
	}
}

func TestPassword(t *testing.T) {
	path := project(t, goodConfig, goodColumns, "")
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	// missing
	r := &kit.Report{}
	checkPassword(cfg, deps("", nil, 0, nil), r)
	if f := find(r, "password"); f == nil || f.Status != kit.StatusError || !strings.Contains(f.Message, "DBANONDUMP_SOURCE_PASSWORD") {
		t.Errorf("missing: %+v", f)
	}
	// present, and never shown
	d := deps("", nil, 0, nil)
	d.Getenv = func(k string) string {
		if k == "DBANONDUMP_SOURCE_PASSWORD" {
			return "s3cret-value"
		}
		return ""
	}
	r = &kit.Report{}
	checkPassword(cfg, d, r)
	f := find(r, "password")
	if f == nil || f.Status != kit.StatusOK || strings.Contains(f.Message+f.Cause+f.Fix, "s3cret-value") {
		t.Errorf("present: %+v", f)
	}
	// a dump as the source needs no password
	cfg.Source.DumpFile = "dump.sql"
	r = &kit.Report{}
	checkPassword(cfg, deps("", nil, 0, nil), r)
	if find(r, "password") != nil {
		t.Errorf("a dump source should not ask for a password: %+v", r.Findings)
	}
}
