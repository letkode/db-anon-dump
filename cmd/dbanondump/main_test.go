package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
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
		if !strings.Contains(usage(), want) {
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

// capture runs f and returns what it wrote to stdout and stderr.
func capture(t *testing.T, f func()) (stdout, stderr string) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	ro, wo, _ := os.Pipe()
	re, we, _ := os.Pipe()
	os.Stdout, os.Stderr = wo, we
	f()
	wo.Close()
	we.Close()
	os.Stdout, os.Stderr = oldOut, oldErr
	var bo, be bytes.Buffer
	bo.ReadFrom(ro)
	be.ReadFrom(re)
	return bo.String(), be.String()
}

func inSpanish(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { msg.Init(i18n.En) })
	t.Setenv("DBANONDUMP_LANG", "es")
	t.Setenv("DBANONDUMP_USER_CONFIG", filepath.Join(t.TempDir(), "config.toml"))
}

func TestUsageInSpanishKeepsEveryFlag(t *testing.T) {
	t.Cleanup(func() { msg.Init(i18n.En) })
	msg.Init(i18n.En)
	english := usage()
	msg.Init(i18n.Es)
	spanish := usage()
	if !strings.Contains(spanish, "Uso:") || strings.Contains(spanish, "Usage:") {
		t.Errorf("not Spanish:\n%s", spanish)
	}
	for _, token := range regexp.MustCompile(`--[a-z-]+|dbanondump (?:init|run|check|validate|doctor|update|setup|config|version)`).FindAllString(english, -1) {
		if !strings.Contains(spanish, token) {
			t.Errorf("the Spanish usage lacks %q", token)
		}
	}
}

func TestUnknownCommandInSpanish(t *testing.T) {
	inSpanish(t)
	var code int
	_, stderr := capture(t, func() { code = run([]string{"nope"}) })
	if code != pipeline.ExitUsage || !strings.Contains(stderr, "comando desconocido") || strings.Contains(stderr, "unknown command") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

func TestNoArgumentsPrintsTheSpanishUsage(t *testing.T) {
	inSpanish(t)
	_, stderr := capture(t, func() { run(nil) })
	if !strings.Contains(stderr, "Uso:") {
		t.Errorf("stderr %q", stderr)
	}
}

func TestInitNextStepsInSpanish(t *testing.T) {
	inSpanish(t)
	_, stderr := capture(t, func() { run([]string{"init", t.TempDir()}) })
	if !strings.Contains(stderr, "siguiente:") || !strings.Contains(stderr, "creado") || strings.Contains(stderr, "created") {
		t.Errorf("stderr %q", stderr)
	}
}

func TestUnreadablePersonalConfigWarningUsesTheResolvedLanguage(t *testing.T) {
	t.Cleanup(func() { msg.Init(i18n.En) })
	t.Setenv("DBANONDUMP_LANG", "es")
	t.Setenv("DBANONDUMP_USER_CONFIG", t.TempDir()) // a folder cannot be read as a file
	_, stderr := capture(t, func() { run([]string{"version"}) })
	if !strings.Contains(stderr, "aviso:") || strings.Contains(stderr, "warning:") {
		t.Errorf("stderr %q", stderr)
	}
}

func TestLineLoggerWritesTheTextAsIs(t *testing.T) {
	_, stderr := capture(t, func() { lineLogger(nil)("%s", "100% listo: %d") })
	if stderr != "[dbanondump] 100% listo: %d\n" {
		t.Errorf("stderr %q", stderr)
	}
}

func TestSubcommandHelpIsTheTranslatedUsage(t *testing.T) {
	inSpanish(t)
	msg.Init(i18n.Es)
	for name, call := range map[string]func() int{
		"doctor": func() int { return runDoctor([]string{"-h"}, io.Discard, healthyDeps()) },
		"update": func() int { return runUpdate([]string{"-h"}) },
		"setup":  func() int { return runSetup([]string{"-h"}) },
	} {
		var code int
		_, stderr := capture(t, func() { code = call() })
		if code != 0 || !strings.Contains(stderr, "Uso:") || strings.Contains(stderr, "Usage of") {
			t.Errorf("%s -h: exit %d, stderr %q", name, code, stderr)
		}
	}
}

func TestEnglishUsageEndsWithOneNewline(t *testing.T) {
	t.Cleanup(func() { msg.Init(i18n.En) })
	msg.Init(i18n.En)
	if u := usage(); !strings.HasSuffix(u, "8 update failed\n") {
		t.Errorf("usage ends with %q", u[len(u)-30:])
	}
}

func TestConfigSetLanguageSavesIt(t *testing.T) {
	t.Cleanup(func() { msg.Init(i18n.En) })
	path := filepath.Join(t.TempDir(), "config.toml")
	t.Setenv("DBANONDUMP_LANG", "")
	t.Setenv("DBANONDUMP_USER_CONFIG", path)
	var code int
	stdout, _ := capture(t, func() { code = run([]string{"config", "set", "ui.language", "es"}) })
	data, _ := os.ReadFile(path)
	if code != 0 || !strings.Contains(string(data), `language = "es"`) || !strings.Contains(stdout, "es") {
		t.Errorf("exit %d, file %q, stdout %q", code, data, stdout)
	}
}

func TestConfigSetRejectsWhatItCannotSet(t *testing.T) {
	for name, args := range map[string][]string{
		"other key":        {"config", "set", "ui.theme", "es"},
		"unsupported lang": {"config", "set", "ui.language", "fr"},
		"no value":         {"config", "set", "ui.language"},
		"no key":           {"config", "set"},
		"no subcommand":    {"config"},
		"unknown action":   {"config", "get", "ui.language"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Cleanup(func() { msg.Init(i18n.En) })
			path := filepath.Join(t.TempDir(), "config.toml")
			t.Setenv("DBANONDUMP_LANG", "")
			t.Setenv("DBANONDUMP_USER_CONFIG", path)
			var code int
			capture(t, func() { code = run(args) })
			if _, err := os.Stat(path); code != pipeline.ExitUsage || err == nil {
				t.Errorf("exit %d, file exists: %v", code, err == nil)
			}
		})
	}
}

func TestConfigSetErrorsInSpanish(t *testing.T) {
	inSpanish(t)
	var code int
	_, stderr := capture(t, func() { code = run([]string{"config", "set", "ui.theme", "es"}) })
	if code != pipeline.ExitUsage || !strings.Contains(stderr, "ui.language") || strings.Contains(stderr, "only") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}
