package suggest

import (
	"sort"
	"strings"

	"go.letkode.cl/dbanondump/internal/config"
	"go.letkode.cl/dbanondump/internal/engine"
	"go.letkode.cl/dbanondump/internal/msg"
	"go.letkode.cl/dbanondump/internal/pattern"
	"go.letkode.cl/dbanondump/internal/plan"
)

// Entry is what --suggest proposes for one column. Only Active entries are written as real rules.
type Entry struct {
	Table, Column, Pattern, Note string
	Active                       bool
}

// Defaults are the built-in suggestions. One is active when it anonymises: {KEEP} would leave the real data
// in the dump, so only the person (or one of their rules) can decide that.
func Defaults(d engine.Dialect, cols []plan.AuditCol) []Entry {
	out := make([]Entry, len(cols))
	for i, c := range cols {
		pat, note := suggestion(d, c)
		out[i] = Entry{Table: c.Table, Column: c.Column, Pattern: pat, Note: note, Active: !isKeep(d, pat)}
	}
	return out
}

func isKeep(d engine.Dialect, pat string) bool {
	res, err := pattern.Parse(pat, d.QuoteString)
	return err == nil && res.Kind == pattern.Keep
}

// Resolve proposes a pattern for every column without one that the audit flagged or that a rule names.
// Precedence: rules "table.column", rules "*.column", keep_tables, built-in suggestion. Tables in skip
// (schema_only) get no entry but still count as matched. unused lists the settings that match nothing.
func Resolve(d engine.Dialect, s *config.Suggest, tables []string, skip map[string]bool,
	meta map[string][]engine.Column, rules map[string]map[string]config.Rule, audit []plan.AuditCol) (entries []Entry, unused []string) {
	if s == nil {
		s = &config.Suggest{}
	}
	flagged := map[[2]string]plan.AuditCol{}
	for _, a := range audit {
		flagged[[2]string{a.Table, a.Column}] = a
	}
	keep := config.MatchTables(tables, s.KeepTables)
	used := map[string]bool{}
	for _, t := range tables {
		hasID := false
		for _, c := range meta[t] {
			hasID = hasID || c.Name == "id"
		}
		for _, c := range meta[t] {
			key := t + "." + c.Name
			pat, ruled := s.Rules[key]
			if ruled {
				used[key] = true
			}
			if any, ok := s.Rules["*."+c.Name]; ok {
				used["*."+c.Name] = true
				if !ruled {
					pat, ruled = any, true
				}
			}
			if _, ok := rules[t][c.Name]; ok || skip[t] {
				continue
			}
			if _, ok := rules["*"][c.Name]; ok {
				continue
			}
			a, isFlagged := flagged[[2]string{t, c.Name}]
			var e Entry
			switch {
			case ruled:
				e = Entry{Pattern: pat, Note: msg.T("suggest.note.rule"), Active: true}
			case !isFlagged:
				continue
			case keep[t]:
				e = Entry{Pattern: "{KEEP}", Note: "keep_tables", Active: true}
			default:
				e = Defaults(d, []plan.AuditCol{a})[0]
				// a UNIQUE string needs `id` to move the old values out of the way, whatever the pattern
				if c.Unique && !hasID && d.IsString(c.DataType) {
					e.Active, e.Note = false, e.Note+": UNIQUE and the table has no `id` column"
				}
			}
			e.Table, e.Column = t, c.Name
			entries = append(entries, e)
		}
	}
	for _, spec := range s.KeepTables {
		if len(config.MatchTables(tables, []string{spec})) == 0 {
			unused = append(unused, "keep_tables: "+spec)
		}
	}
	for k := range s.Rules {
		// a wildcard may legitimately name a column that only some projects have
		if !used[k] && !strings.HasPrefix(k, "*.") {
			unused = append(unused, "rules: "+k)
		}
	}
	sort.Strings(unused)
	return entries, unused
}
