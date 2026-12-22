package doctor

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	kit "github.com/letkode/go-cli-kit/doctor"

	"github.com/letkode/db-anon-dump/internal/config"
)

func TestMysqlPrivilege(t *testing.T) {
	for grants, want := range map[string]bool{
		"GRANT ALL PRIVILEGES ON *.* TO `u`@`%`":       true,
		"GRANT SELECT, RELOAD ON *.* TO `u`@`%`":       true,
		"GRANT SELECT, FLUSH_TABLES ON *.* TO `u`@`%`": true,
		"GRANT SELECT ON `app`.* TO `u`@`%`":           false,
		"GRANT ALL PRIVILEGES ON `app`.* TO `u`@`%`":   false,
		"GRANT USAGE ON *.* TO `u`@`%`":                false,
	} {
		if got := mysqlPrivilege([]string{grants}); got != want {
			t.Errorf("%s = %v", grants, got)
		}
	}
}

func TestPgMajor(t *testing.T) {
	for image, want := range map[string]int{"postgres:16": 16, "postgres:15.4-alpine": 15, "registry.example.com/pg/postgres:17": 17} {
		if got, ok := pgMajor(image); !ok || got != want {
			t.Errorf("pgMajor(%q) = %d, %v", image, got, ok)
		}
	}
	if _, ok := pgMajor("postgres:latest"); ok {
		t.Error("latest has no major")
	}
}

func load(t *testing.T, config string) *config.Config {
	t.Helper()
	cfg, err := loadConfig(project(t, config, "users:\n  email: \"'x'\"\n", ""))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func run(cfg *config.Config, open func(string, string) (*sql.DB, error), password string) *kit.Report {
	r := &kit.Report{}
	checkSource(context.Background(), cfg, open, func(string) string { return password }, r)
	return r
}

func severe(r *kit.Report) []kit.Finding {
	var out []kit.Finding
	for _, f := range r.Findings {
		if f.Status != kit.StatusOK {
			out = append(out, f)
		}
	}
	return out
}

func TestSourceUnreachable(t *testing.T) {
	open := func(string, string) (*sql.DB, error) {
		return nil, errors.New("dial tcp: lookup db.example.com: no such host (password hunter2)")
	}
	r := run(load(t, goodConfig), open, "hunter2")
	f := find(r, "source")
	if f == nil || f.Status != kit.StatusError || f.Cause == "" || f.Fix == "" {
		t.Fatalf("finding = %+v", f)
	}
	for _, x := range r.Findings {
		if strings.Contains(x.Message+x.Cause+x.Fix, "hunter2") {
			t.Errorf("the password leaked: %+v", x)
		}
	}
}

func TestSourceHealthy(t *testing.T) {
	cfg := load(t, goodConfig)
	open := fakeOpen(tablesAnswer("users"), columnsAnswer("users.id", "users.email"), oneValue("SHOW GRANTS", "GRANT ALL PRIVILEGES ON *.* TO u"))
	if bad := severe(run(cfg, open, "pw")); len(bad) != 0 {
		t.Errorf("unexpected findings: %+v", bad)
	}
}

func TestSourceMissingColumn(t *testing.T) {
	cfg := load(t, goodConfig)
	open := fakeOpen(tablesAnswer("users"), columnsAnswer("users.id"), oneValue("SHOW GRANTS", "GRANT ALL PRIVILEGES ON *.* TO u"))
	f := find(run(cfg, open, "pw"), "columns")
	if f == nil || f.Status != kit.StatusError || !strings.Contains(f.Message, "users.email") {
		t.Errorf("finding = %+v", f)
	}
}

func TestSourceNoTables(t *testing.T) {
	cfg := load(t, strings.Replace(goodConfig, `include: ["*"]`, `include: ["nothing_*"]`, 1))
	open := fakeOpen(tablesAnswer("users"), oneValue("SHOW GRANTS", "GRANT ALL PRIVILEGES ON *.* TO u"))
	if f := find(run(cfg, open, "pw"), "tables"); f == nil || f.Status != kit.StatusError {
		t.Errorf("finding = %+v", f)
	}
}

func TestMysqlRELOAD(t *testing.T) {
	answers := []fakeRows{tablesAnswer("users"), columnsAnswer("users.id", "users.email"), oneValue("SHOW GRANTS", "GRANT SELECT ON `app`.* TO u")}
	other := load(t, strings.Replace(goodConfig, "tables:", "temp: {image: \"mysql:8.0.36\"}\ntables:", 1))
	if f := find(run(other, fakeOpen(answers...), "pw"), "privilege"); f == nil || f.Status != kit.StatusWarn {
		t.Errorf("another image: %+v", f)
	}
	if f := find(run(load(t, goodConfig), fakeOpen(answers...), "pw"), "privilege"); f == nil || f.Status != kit.StatusOK {
		t.Errorf("default image: %+v", f)
	}
}

func TestPostgresImageOlder(t *testing.T) {
	pg := strings.Replace(goodConfig, "engine: mysql", "engine: postgres", 1)
	for version, want := range map[string]kit.Status{"170002": kit.StatusError, "160004": kit.StatusOK} {
		cfg := load(t, pg)
		open := fakeOpen(tablesAnswer("users"), columnsAnswer("users.id", "users.email"), oneValue("server_version_num", version))
		if f := find(run(cfg, open, "pw"), "pg-version"); f == nil || f.Status != want {
			t.Errorf("server %s: %+v", version, f)
		}
	}
}

func TestOfflineSkipsSource(t *testing.T) {
	calls := 0
	d := deps("/var/lib/docker\n", nil, 10*GB, nil)
	d.Getenv = func(string) string { return "pw" }
	d.Open = func(string, string) (*sql.DB, error) { calls++; return nil, errors.New("must not be called") }
	path := project(t, goodConfig, goodColumns, "")
	Run(context.Background(), Options{ConfigPath: path, Offline: true, Deps: d})
	dump := project(t, strings.Replace(goodConfig, "source: {", "source: {dump_file: d.sql, ", 1), goodColumns, "")
	Run(context.Background(), Options{ConfigPath: dump, Deps: d})
	if calls != 0 {
		t.Errorf("the source was opened %d time(s)", calls)
	}
}

func TestPgMajorTricky(t *testing.T) {
	for image, want := range map[string]int{
		"registry.example.com:5000/postgres:16": 16, "postgres:16-alpine": 16, "postgis/postgis:16-3.4": 16,
		"postgres:16@sha256:0123abcd": 16, "registry.example.com:5000/postgis/postgis:15.3": 15,
	} {
		if got, ok := pgMajor(image); !ok || got != want {
			t.Errorf("pgMajor(%q) = %d, %v; want %d", image, got, ok, want)
		}
	}
	for _, image := range []string{"registry.example.com:5000/postgres", "postgres@sha256:0123abcd", "postgres", "ghcr.io/x/pg17:1.0", "mycompany/db:16"} {
		if got, ok := pgMajor(image); ok {
			t.Errorf("pgMajor(%q) = %d, want unknown", image, got)
		}
	}
}
