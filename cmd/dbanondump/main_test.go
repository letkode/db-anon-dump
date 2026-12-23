package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.letkode.cl/cli-kit/i18n"
	"go.letkode.cl/dbanondump/internal/doctor"
	"go.letkode.cl/dbanondump/internal/msg"
	"go.letkode.cl/dbanondump/internal/pipeline"
	"go.letkode.cl/dbanondump/internal/setup"
)

func healthyDeps() doctor.Deps {
	return doctor.Deps{
		Getenv:    func(string) string { return "pw" },
		Run:       func(context.Context, string, ...string) ([]byte, error) { return []byte("/var/lib/docker\n"), nil },
		FreeBytes: func(string) (uint64, error) { return 50 << 30, nil },
		LoadEnv:   func(string) ([]string, error) { return nil, nil },
	}
}

func project(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"config.yaml":  "version: 1\nengine: mysql\nsource: {host: db.example.com, user: reader, database: app}\ntables: {include: [\"*\"]}\n",
		"columns.yaml": "users:\n  email: \"'x'\"\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "config.yaml")
}

func TestDoctorExitCodes(t *testing.T) {
	var out bytes.Buffer
	if code := runDoctor([]string{"-c", project(t), "--offline"}, &out, healthyDeps()); code != 0 {
		t.Errorf("healthy project: exit %d\n%s", code, out.String())
	}
	out.Reset()
	if code := runDoctor([]string{"-c", filepath.Join(t.TempDir(), "config.yaml"), "--offline"}, &out, healthyDeps()); code != pipeline.ExitCheck {
		t.Errorf("missing config: exit %d\n%s", code, out.String())
	}
	if !strings.Contains(out.String(), "ERROR") || !strings.Contains(out.String(), "Fix:") {
		t.Errorf("text output: %q", out.String())
	}
}

func TestDoctorJSON(t *testing.T) {
	var out bytes.Buffer
	runDoctor([]string{"-c", project(t), "--offline", "--json"}, &out, healthyDeps())
	var findings []map[string]any
	if err := json.Unmarshal(out.Bytes(), &findings); err != nil || len(findings) == 0 {
		t.Fatalf("not a JSON array: %v\n%s", err, out.String())
	}
}

func TestDoctorSpanish(t *testing.T) {
	t.Cleanup(func() { msg.Init(i18n.En) })
	msg.Init(i18n.Es)
	var out bytes.Buffer
	runDoctor([]string{"-c", filepath.Join(t.TempDir(), "config.yaml"), "--offline"}, &out, healthyDeps())
	if !strings.Contains(out.String(), "Arreglo:") || !strings.Contains(out.String(), "no existe") {
		t.Errorf("output: %q", out.String())
	}
}

func TestUsageMentionsNewCommands(t *testing.T) {
	for _, want := range []string{"dbanondump setup", "dbanondump update", "dbanondump doctor", "--offline", "--json", "--lang", "8 update failed", "--check", "--force"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q", want)
		}
	}
}

func TestRunInitsLanguage(t *testing.T) {
	t.Cleanup(func() { msg.Init(i18n.En) })
	t.Setenv("DBANONDUMP_LANG", "es")
	t.Setenv("DBANONDUMP_USER_CONFIG", filepath.Join(t.TempDir(), "config.toml"))
	if code := run([]string{"version"}); code != 0 || msg.Lang() != i18n.Es {
		t.Errorf("exit %d, language %q", code, msg.Lang())
	}
}

func TestSetupExitCodes(t *testing.T) {
	for name, tt := range map[string]struct {
		err  error
		want int
	}{
		"no terminal":  {setup.ErrNoTerminal, pipeline.ExitUsage},
		"cannot write": {&setup.WriteError{Err: errors.New("denied")}, pipeline.ExitConfig},
		"bad language": {errors.New("unsupported language"), pipeline.ExitUsage},
		"fine":         {nil, 0},
	} {
		if got := setupExit(tt.err); got != tt.want {
			t.Errorf("%s: %d, want %d", name, got, tt.want)
		}
	}
}
