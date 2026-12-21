package suggest

import (
	"sort"
	"strings"

	"github.com/letkode/db-anon-dump/internal/config"
)

// Ignored lists the rules that columns.yaml overrides in a way the person should know about: a "table.column"
// rule with a different pattern there, or an anonymising rule where the file keeps the real data.
func Ignored(s *config.Suggest, tables []string, rules map[string]map[string]config.Rule) []string {
	if s == nil {
		return nil
	}
	found := map[string]bool{}
	for key, pat := range s.Rules {
		table, col, _ := strings.Cut(key, ".")
		for _, t := range tables {
			if table != "*" && table != t {
				continue
			}
			have, ok := rules[t][col]
			if !ok {
				have, ok = rules["*"][col]
			}
			if !ok || have.Pattern == pat {
				continue
			}
			if table != "*" || (have.Pattern == "{KEEP}" && pat != "{KEEP}") {
				found["rules: "+key] = true
			}
		}
	}
	var out []string
	for k := range found {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
