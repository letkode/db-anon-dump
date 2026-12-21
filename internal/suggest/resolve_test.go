package suggest

import (
	"reflect"
	"testing"

	"github.com/letkode/db-anon-dump/internal/config"
	"github.com/letkode/db-anon-dump/internal/engine"
	"github.com/letkode/db-anon-dump/internal/plan"
)

func col(name string, unique bool) engine.Column {
	return engine.Column{Name: name, DataType: "varchar", CharMax: 255, Unique: unique}
}

func flag(table, column string, hasID bool) plan.AuditCol {
	return plan.AuditCol{Table: table, Column: column, DataType: "varchar", CharMax: 255, HasID: hasID}
}

func TestResolve(t *testing.T) {
	meta := map[string][]engine.Column{
		"user":   {col("id", true), col("username", true), col("email", false), col("name", false), col("roles", false), col("cv", false), col("phone", false)},
		"course": {col("id", true), col("name", false), col("email", false), col("title", false)},
		"log":    {col("email", true)},
		"mail":   {col("email", false)},
	}
	audit := []plan.AuditCol{
		flag("course", "name", true), flag("course", "email", true), flag("log", "email", false),
		flag("user", "username", true), flag("user", "email", true), flag("user", "name", true), flag("user", "phone", true),
	}
	rules := map[string]map[string]config.Rule{"user": {"phone": {Pattern: "{NULL}"}}}
	s := &config.Suggest{
		KeepTables: []string{"cour*", "nothing_*"},
		Rules: map[string]string{
			"*.name": "Nombre {id}", "user.name": "U{id}", "*.roles": "{KEEP}", "user.cv": "{NULL}",
			"course.email": "c-{id}@example.test", "user.typo": "x", "mail.email": "m",
		},
	}
	got, unused := Resolve(engine.MySQL{}, s, []string{"course", "log", "mail", "user"}, map[string]bool{"mail": true}, meta, rules, audit)

	type row struct {
		col, pat string
		active   bool
	}
	var rows []row
	for _, e := range got {
		rows = append(rows, row{e.Table + "." + e.Column, e.Pattern, e.Active})
	}
	want := []row{
		{"course.name", "Nombre {id}", true},          // *.column beats keep_tables
		{"course.email", "c-{id}@example.test", true}, // table.column beats keep_tables
		{"log.email", "{NULL}", false},                // UNIQUE without id: no pattern can be applied
		{"user.username", "{KEEP}", false},            // ambiguous and no rule: left for the person
		{"user.email", "user-{id}@example.test", true},
		{"user.name", "U{id}", true},   // table.column beats *.column
		{"user.roles", "{KEEP}", true}, // a rule applies even when the audit did not flag the column
		{"user.cv", "{NULL}", true},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("got  %v\nwant %v", rows, want)
	}
	if !reflect.DeepEqual(unused, []string{"keep_tables: nothing_*", "rules: user.typo"}) {
		t.Errorf("unused = %v", unused)
	}
}

func TestResolveKeepTables(t *testing.T) {
	meta := map[string][]engine.Column{"course": {col("id", true), col("name", false), col("title", false)}}
	got, _ := Resolve(engine.MySQL{}, &config.Suggest{KeepTables: []string{"course"}}, []string{"course"}, nil, meta, nil,
		[]plan.AuditCol{flag("course", "name", true)})
	if len(got) != 1 || got[0].Pattern != "{KEEP}" || !got[0].Active {
		t.Errorf("only the flagged column, active: %+v", got)
	}
}
