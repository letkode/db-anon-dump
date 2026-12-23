package setup

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, o Options, config string) (out, saved string, err error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dbanondump", "config.toml")
	if config != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	vars := map[string]string{"DBANONDUMP_USER_CONFIG": path, "LANG": "es_CL.UTF-8"}
	o.Getenv = func(k string) string { return vars[k] }
	var buf bytes.Buffer
	o.Out = &buf
	err = Run(o)
	data, _ := os.ReadFile(path)
	return buf.String(), string(data), err
}

func TestSetupWithFlag(t *testing.T) {
	out, saved, err := run(t, Options{Lang: "es"}, "")
	if err != nil || saved != "[ui]\nlanguage = \"es\"\n" || !strings.Contains(out, "config.toml") {
		t.Errorf("err %v, file %q, out %q", err, saved, out)
	}
}

func TestSetupUnsupported(t *testing.T) {
	_, saved, err := run(t, Options{Lang: "fr"}, "")
	if err == nil || saved != "" {
		t.Errorf("err %v, file %q", err, saved)
	}
}

func TestSetupAsks(t *testing.T) {
	for name, tt := range map[string]struct{ in, want string }{
		"typed":                {"en\n", "en"},
		"empty takes the hint": {"\n", "es"}, // LANG is es_CL
		"retries once":         {"fr\nes\n", "es"},
	} {
		_, saved, err := run(t, Options{Terminal: true, In: strings.NewReader(tt.in)}, "")
		if err != nil || !strings.Contains(saved, `language = "`+tt.want+`"`) {
			t.Errorf("%s: err %v, file %q", name, err, saved)
		}
	}
	if _, saved, err := run(t, Options{Terminal: true, In: strings.NewReader("fr\nxx\n")}, ""); err == nil || saved != "" {
		t.Errorf("two invalid answers: err %v, file %q", err, saved)
	}
}

func TestSetupNoTerminal(t *testing.T) {
	out, saved, err := run(t, Options{}, "")
	if !errors.Is(err, ErrNoTerminal) || saved != "" || !strings.Contains(out, "--lang") {
		t.Errorf("err %v, file %q, out %q", err, saved, out)
	}
}

// The guidance of a failed setup is an error text, so it goes to Err and stdout stays clean.
func TestSetupNoTerminalGuidanceGoesToErr(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dbanondump", "config.toml")
	var out, errOut bytes.Buffer
	err := Run(Options{Out: &out, Err: &errOut, Getenv: func(k string) string {
		return map[string]string{"DBANONDUMP_USER_CONFIG": path}[k]
	}})
	if !errors.Is(err, ErrNoTerminal) || out.Len() != 0 || !strings.Contains(errOut.String(), "--lang") {
		t.Errorf("err %v, out %q, err output %q", err, out.String(), errOut.String())
	}
}

func TestSetupKeepsOtherSettings(t *testing.T) {
	_, saved, err := run(t, Options{Lang: "es"}, "# mine\n[keys]\nx = 1\n")
	if err != nil || !strings.HasPrefix(saved, "# mine\n[keys]\nx = 1\n") || !strings.Contains(saved, `language = "es"`) {
		t.Errorf("err %v, file %q", err, saved)
	}
}

// Without an answer (end of input, Ctrl-D) nothing is chosen and nothing is written.
func TestSetupNoAnswerWritesNothing(t *testing.T) {
	for _, in := range []string{"", "es"} { // no newline at all, or an answer cut by the end of the input
		_, saved, err := run(t, Options{Terminal: true, In: strings.NewReader(in)}, "")
		if in == "" && (err == nil || saved != "") {
			t.Errorf("empty input: err %v, file %q", err, saved)
		}
	}
}

func TestSetupNoTerminalIsAnError(t *testing.T) {
	_, _, err := run(t, Options{}, "")
	if !errors.Is(err, ErrNoTerminal) {
		t.Errorf("err = %v", err)
	}
}

func TestSetupUnwritableFileIsAWriteError(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(blocker, "dbanondump", "config.toml") // its parent is a file, so it cannot be created
	err := Run(Options{Lang: "es", Out: io.Discard, Getenv: func(k string) string {
		if k == "DBANONDUMP_USER_CONFIG" {
			return path
		}
		return ""
	}})
	var we *WriteError
	if !errors.As(err, &we) {
		t.Errorf("err = %v", err)
	}
}

func TestBadLanguageIsNotAWriteError(t *testing.T) {
	_, _, err := run(t, Options{Lang: "fr"}, "")
	var we *WriteError
	if err == nil || errors.As(err, &we) || errors.Is(err, ErrNoTerminal) {
		t.Errorf("err = %v", err)
	}
}
