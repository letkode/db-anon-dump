package doctor

import (
	"context"
	"database/sql"
	"path/filepath"
	"strconv"
	"strings"

	kit "go.letkode.cl/cli-kit/doctor"

	"github.com/letkode/db-anon-dump/internal/config"
	"github.com/letkode/db-anon-dump/internal/engine"
	"github.com/letkode/db-anon-dump/internal/msg"
	"github.com/letkode/db-anon-dump/internal/pipeline"
	"github.com/letkode/db-anon-dump/internal/plan"
)

// mysqlPrivilege reports whether the grants of the account include RELOAD or FLUSH_TABLES, or everything,
// on all databases.
func mysqlPrivilege(grants []string) bool {
	for _, g := range grants {
		privs, rest, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(g), "GRANT "), " ON ")
		if !ok || !strings.HasPrefix(rest, "*.*") {
			continue
		}
		for _, p := range strings.Split(privs, ",") {
			switch strings.ToUpper(strings.TrimSpace(p)) {
			case "ALL PRIVILEGES", "ALL", "RELOAD", "FLUSH_TABLES":
				return true
			}
		}
	}
	return false
}

// pgMajor is the major version of a postgres or postgis image, from its tag ("postgres:16", "postgres:15.4-alpine",
// "registry:5000/postgis/postgis:16-3.4"). For anything else (no tag, a digest only, another repository) it
// reports that it cannot tell.
func pgMajor(image string) (int, bool) {
	name, _, _ := strings.Cut(image, "@") // a digest says nothing about the version
	name = name[strings.LastIndex(name, "/")+1:]
	repo, tag, ok := strings.Cut(name, ":")
	if !ok || (repo != "postgres" && repo != "postgis") {
		return 0, false
	}
	end := 0
	for end < len(tag) && tag[end] >= '0' && tag[end] <= '9' {
		end++
	}
	n, err := strconv.Atoi(tag[:end])
	return n, err == nil
}

// mask hides the password in a text that comes from a driver.
func mask(text, password string) string {
	if password == "" {
		return text
	}
	return strings.ReplaceAll(text, password, "***")
}

func connectionFix(cause string) string {
	c := strings.ToLower(cause)
	switch {
	case strings.Contains(c, "access denied"), strings.Contains(c, "authentication failed"), strings.Contains(c, "password"):
		return msg.T("doctor.source.fix.auth")
	case strings.Contains(c, "no such host"), strings.Contains(c, "refused"), strings.Contains(c, "timeout"), strings.Contains(c, "unreachable"):
		return msg.T("doctor.source.fix.network")
	}
	return msg.T("doctor.source.fix.other")
}

// checkSource reads the source database, read only: it connects, lists the tables, compares columns.yaml with
// the real columns and checks what the dump of that engine needs.
func checkSource(ctx context.Context, cfg *config.Config, open func(driver, dsn string) (*sql.DB, error), getenv func(string) string, r *kit.Report) {
	d, err := engine.Get(cfg.Engine)
	if err != nil {
		return // already reported by the project check
	}
	password := getenv(cfg.Source.PasswordEnv)
	if password == "" {
		return // already reported by the password check
	}
	s := cfg.Source
	db, err := open(d.DriverName(), d.DSN(s.Host, s.Port, s.User, password, s.Database))
	var universe []string
	if err == nil {
		defer db.Close()
		universe, err = pipeline.ListTables(ctx, d, db, s.Database)
	}
	if err != nil {
		cause := mask(err.Error(), password)
		finding(r, kit.StatusError, "source", msg.T("doctor.source.unreachable", s.Host, s.Port, s.Database), cause, connectionFix(cause))
		return
	}
	finding(r, kit.StatusOK, "source", msg.T("doctor.source.ok", s.Host, s.Port, len(universe)), "", "")

	tables, err := config.SelectTables(universe, cfg.Tables.Include, cfg.Tables.Exclude)
	if err != nil || len(tables) == 0 {
		cause := msg.T("doctor.tables.none.cause", len(universe))
		if err != nil {
			cause = err.Error()
		}
		finding(r, kit.StatusError, "tables", msg.T("doctor.tables.none"), cause, msg.T("doctor.tables.none.fix"))
		return
	}
	finding(r, kit.StatusOK, "tables", msg.T("doctor.tables.ok", len(tables)), "", "")
	checkColumns(ctx, cfg, d, db, tables, password, r)

	image := cfg.Temp.Image
	if image == "" {
		image = d.DefaultImage()
	}
	switch d.Name() {
	case "mysql", "mariadb":
		checkMysqlPrivilege(ctx, d, db, image, password, r)
	case "postgres":
		checkPostgresVersion(ctx, db, image, password, r)
	}
}

func checkColumns(ctx context.Context, cfg *config.Config, d engine.Dialect, db *sql.DB, tables []string, password string, r *kit.Report) {
	aud, err := cfg.Auditor(d)
	if err != nil {
		return // reported by validate
	}
	meta, err := pipeline.LoadMeta(ctx, d, db, cfg.Source.Database, tables)
	if err != nil {
		finding(r, kit.StatusError, "columns", msg.T("doctor.columns.unreadable"), mask(err.Error(), password), msg.T("doctor.source.fix.other"))
		return
	}
	_, errs := plan.Build(d, aud, tables, meta, cfg.Rules)
	for _, e := range errs {
		finding(r, kit.StatusError, "columns", e.Error(), "", msg.T("doctor.columns.fix"))
	}
	if len(errs) == 0 {
		finding(r, kit.StatusOK, "columns", msg.T("doctor.columns.ok", filepath.Base(cfg.ColumnsPath)), "", "")
	}
}

func checkMysqlPrivilege(ctx context.Context, d engine.Dialect, db *sql.DB, image, password string, r *kit.Report) {
	rows, err := db.QueryContext(ctx, "SHOW GRANTS FOR CURRENT_USER")
	if err != nil {
		finding(r, kit.StatusWarn, "privilege", msg.T("doctor.privilege.unreadable"), mask(err.Error(), password), "")
		return
	}
	defer rows.Close()
	var grants []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err == nil {
			grants = append(grants, g)
		}
	}
	if err := rows.Err(); err != nil {
		finding(r, kit.StatusWarn, "privilege", msg.T("doctor.privilege.unreadable"), mask(err.Error(), password), "")
		return
	}
	switch {
	case mysqlPrivilege(grants):
		finding(r, kit.StatusOK, "privilege", msg.T("doctor.privilege.ok"), "", "")
	case image == d.DefaultImage():
		finding(r, kit.StatusOK, "privilege", msg.T("doctor.privilege.default", image), "", "")
	default:
		finding(r, kit.StatusWarn, "privilege", msg.T("doctor.privilege.warn"), msg.T(causeKey(d), image), msg.T("doctor.privilege.warn.fix", d.DefaultImage()))
	}
}

// causeKey is the text that explains why RELOAD may be needed, for the dump tool of the engine.
func causeKey(d engine.Dialect) string {
	if d.Name() == "mariadb" {
		return "doctor.privilege.warn.cause.mariadb"
	}
	return "doctor.privilege.warn.cause"
}

func checkPostgresVersion(ctx context.Context, db *sql.DB, image, password string, r *kit.Report) {
	var raw string
	if err := db.QueryRowContext(ctx, "SHOW server_version_num").Scan(&raw); err != nil {
		finding(r, kit.StatusWarn, "pg-version", msg.T("doctor.pg.unreadable"), mask(err.Error(), password), "")
		return
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		finding(r, kit.StatusWarn, "pg-version", msg.T("doctor.pg.unparsable", raw), "", "")
		return
	}
	server := n / 10000
	imageMajor, ok := pgMajor(image)
	switch {
	case !ok:
		return // an image such as postgres:latest: nothing to compare
	case imageMajor < server:
		finding(r, kit.StatusError, "pg-version", msg.T("doctor.pg.older", image, server), msg.T("doctor.pg.older.cause"), msg.T("doctor.pg.older.fix", server))
	default:
		finding(r, kit.StatusOK, "pg-version", msg.T("doctor.pg.ok", server, image), "", "")
	}
}
