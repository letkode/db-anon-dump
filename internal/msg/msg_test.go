package msg

import (
	"os"
	"path/filepath"
	"testing"

	"go.letkode.cl/cli-kit/i18n"
)

func TestParity(t *testing.T) {
	if diff := i18n.Parity(tables); diff != nil {
		t.Fatal(diff)
	}
}

func TestTDefaultsToEnglish(t *testing.T) {
	if got := T("setup.saved", "es", "/x"); got != "Language saved: es (/x)" {
		t.Errorf("T = %q", got)
	}
}

func TestInit(t *testing.T) {
	t.Cleanup(func() { Init(i18n.En) })
	Init(i18n.Es)
	if Lang() != i18n.Es {
		t.Errorf("Lang = %q", Lang())
	}
	if got := T("setup.saved", "es", "/x"); got != "Idioma guardado: es (/x)" {
		t.Errorf("T = %q", got)
	}
}

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func configWith(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestResolve(t *testing.T) {
	saved := configWith(t, "[ui]\nlanguage = \"en\"\n")
	for name, tt := range map[string]struct {
		vars map[string]string
		want i18n.Lang
	}{
		"env wins over file":    {map[string]string{"DBANONDUMP_LANG": "es", "DBANONDUMP_USER_CONFIG": saved, "LANG": "en_US"}, i18n.Es},
		"file wins over LANG":   {map[string]string{"DBANONDUMP_USER_CONFIG": saved, "LANG": "es_CL.UTF-8"}, i18n.En},
		"system language":       {map[string]string{"DBANONDUMP_USER_CONFIG": configWith(t, ""), "LANG": "es_CL.UTF-8"}, i18n.Es},
		"nothing means English": {map[string]string{"DBANONDUMP_USER_CONFIG": configWith(t, "")}, i18n.En},
	} {
		got, err := Resolve(env(tt.vars))
		if err != nil || got != tt.want {
			t.Errorf("%s: Resolve = %q, %v; want %q", name, got, err, tt.want)
		}
	}
}

func TestResolveInvalidFile(t *testing.T) {
	bad := configWith(t, "[ui\n")
	got, err := Resolve(env(map[string]string{"DBANONDUMP_USER_CONFIG": bad, "LANG": "es_CL"}))
	if err == nil || got != i18n.Es {
		t.Errorf("Resolve = %q, %v; want es and an error", got, err)
	}
}

func TestErrUsesTheActiveLanguage(t *testing.T) {
	t.Cleanup(func() { Init(i18n.En) })
	Init(i18n.Es)
	if err := Err("setup.next"); err == nil || err.Error() != T("setup.next") || err.Error() == "Next: dbanondump init" {
		t.Errorf("err = %v", err)
	}
}

func TestJoinRejectsDuplicateKeys(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a duplicate key must panic")
		}
	}()
	join(map[string]string{"a": "1"}, map[string]string{"a": "2"})
}

func TestJoinKeepsEveryKey(t *testing.T) {
	got := join(map[string]string{"a": "1"}, map[string]string{"b": "2"})
	if len(got) != 2 || got["a"] != "1" || got["b"] != "2" {
		t.Errorf("got %v", got)
	}
}
