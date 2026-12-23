package doctor

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	kit "go.letkode.cl/cli-kit/doctor"

	"github.com/letkode/db-anon-dump/internal/msg"
)

func warnings(r *kit.Report) int {
	n := 0
	for _, f := range r.Findings {
		if f.Status == kit.StatusWarn {
			n++
		}
	}
	return n
}

func TestEmptyColumnsGivesOneWarning(t *testing.T) {
	r := &kit.Report{}
	checkProject(Options{ConfigPath: project(t, goodConfig, "# nothing yet\n", "")}, r)
	if n := warnings(r); n != 1 {
		t.Errorf("want one WARN, got %d: %+v", n, r.Findings)
	}
}

func TestPostgresVersionErrorHidesThePassword(t *testing.T) {
	cfg := load(t, strings.Replace(goodConfig, "engine: mysql", "engine: postgres", 1))
	open := fakeOpen(tablesAnswer("users"), columnsAnswer("users.id", "users.email"), failing("server_version_num", errors.New("auth failed for pw123")))
	f := find(run(cfg, open, "pw123"), "pg-version")
	if f == nil || strings.Contains(f.Cause, "pw123") {
		t.Errorf("finding = %+v", f)
	}
}

func TestPrivilegeErrorHidesThePassword(t *testing.T) {
	open := fakeOpen(tablesAnswer("users"), columnsAnswer("users.id", "users.email"), failing("SHOW GRANTS", errors.New("denied for pw123")))
	f := find(run(load(t, goodConfig), open, "pw123"), "privilege")
	if f == nil || strings.Contains(f.Cause, "pw123") {
		t.Errorf("finding = %+v", f)
	}
}

func TestUnparsablePostgresVersionIsReported(t *testing.T) {
	cfg := load(t, strings.Replace(goodConfig, "engine: mysql", "engine: postgres", 1))
	open := fakeOpen(tablesAnswer("users"), columnsAnswer("users.id", "users.email"), oneValue("server_version_num", "abc"))
	if f := find(run(cfg, open, "pw"), "pg-version"); f == nil || f.Status != kit.StatusWarn {
		t.Errorf("finding = %+v", f)
	}
}

func TestGrantsReadFailingHalfwayIsReported(t *testing.T) {
	grants := oneValue("SHOW GRANTS", "GRANT SELECT ON `app`.* TO u")
	grants.after = errors.New("connection lost")
	open := fakeOpen(tablesAnswer("users"), columnsAnswer("users.id", "users.email"), grants)
	if f := find(run(load(t, goodConfig), open, "pw"), "privilege"); f == nil || f.Status != kit.StatusWarn {
		t.Errorf("finding = %+v", f)
	}
}

func TestMariadbPrivilegeTextDoesNotNameMysqldump(t *testing.T) {
	cfg := load(t, strings.Replace(strings.Replace(goodConfig, "engine: mysql", "engine: mariadb", 1), "tables:", "temp: {image: \"mariadb:10.6\"}\ntables:", 1))
	open := fakeOpen(tablesAnswer("users"), columnsAnswer("users.id", "users.email"), fakeRows{match: "SHOW GRANTS", cols: []string{"v"}, rows: [][]driver.Value{{"GRANT SELECT ON `app`.* TO u"}}})
	f := find(run(cfg, open, "pw"), "privilege")
	if f == nil || f.Status != kit.StatusWarn || strings.Contains(f.Cause, "mysqldump") {
		t.Errorf("finding = %+v", f)
	}
}

func TestDockerInfoHasATimeout(t *testing.T) {
	d := deps("/var/lib/docker\n", nil, 10*GB, nil)
	var limit time.Time
	d.Run = func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
		limit, _ = ctx.Deadline()
		return []byte("/var/lib/docker\n"), nil
	}
	checkDocker(context.Background(), d, &kit.Report{})
	if limit.IsZero() {
		t.Error("docker info runs without a time limit")
	}
}

func TestRemoteDockerSkipsTheSpaceCheck(t *testing.T) {
	d := deps("/var/lib/docker\n", nil, 0, nil)
	d.Getenv = func(k string) string {
		if k == "DOCKER_HOST" {
			return "tcp://build.example.com:2375"
		}
		return ""
	}
	d.FreeBytes = func(string) (uint64, error) { t.Error("measured a local path for a remote daemon"); return 0, nil }
	r := &kit.Report{}
	checkDocker(context.Background(), d, r)
	if f := find(r, "docker"); f == nil || f.Status != kit.StatusOK {
		t.Errorf("docker = %+v", f)
	}
	if f := find(r, "docker-space"); f != nil {
		t.Errorf("docker-space = %+v", f)
	}
}

func TestValidateFixNamesFunctionsYaml(t *testing.T) {
	if got := msg.T("doctor.project.validate.fix"); !strings.Contains(got, "functions.yaml") {
		t.Errorf("fix = %q", got)
	}
}
