package suggest

import (
	"reflect"
	"strings"
	"testing"

	"github.com/letkode/db-anon-dump/internal/config"
)

var more = []Entry{
	{Table: "admin", Column: "name", Pattern: "{KEEP}", Active: true},
	{Table: "other", Column: "null", Pattern: "{NULL}", Active: true},
}

func TestMergeRefusesAnchorsAndAliases(t *testing.T) {
	in := "admin: &a {phone: \"{NULL}\"}\nstaff: *a\n"
	if _, _, _, err := Merge([]byte(in), more); err == nil {
		t.Error("adding to an anchored table would also change its aliases")
	}
}

func TestMergeRefusesSecondDocument(t *testing.T) {
	if _, _, _, err := Merge([]byte("a:\n  b: x\n---\nc:\n  d: y\n"), more); err == nil {
		t.Error("expected an error")
	}
}

func TestMergeOnlyInsertsLines(t *testing.T) {
	in := "---\n# head\nadmin:\n    phone: \"{NULL}\"   # why\n\n    note: |-\n      a\n\n      b\n# between\n\nuser:\n    email: x\n# tail\n"
	out, added, _, err := Merge([]byte(in), more)
	if err != nil || added != 2 {
		t.Fatalf("%d %v", added, err)
	}
	want := "---\n# head\nadmin:\n    phone: \"{NULL}\"   # why\n\n    note: |-\n      a\n\n      b\n    name: \"{KEEP}\"\n# between\n\nuser:\n    email: x\n# tail\nother:\n  \"null\": \"{NULL}\"\n"
	if string(out) != want {
		t.Errorf("got\n%q\nwant\n%q", out, want)
	}
}

func TestMergeKeepsCRLF(t *testing.T) {
	out, _, _, err := Merge([]byte("admin:\r\n  phone: x\r\n"), append(more, Entry{Table: "z", Column: "c", Pattern: "{KEEP}"}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(out), "\n") != strings.Count(string(out), "\r\n") {
		t.Errorf("mixed line endings: %q", out)
	}
}

func TestMergeEmptyTables(t *testing.T) {
	for _, in := range []string{"admin:\nuser:\n  a: b\n", "admin: {}  # none yet\n"} {
		out, _, _, err := Merge([]byte(in), more[:1])
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if decode(t, out)["admin"]["name"] != "{KEEP}" || (strings.Contains(in, "#") && !strings.Contains(string(out), "# none yet")) {
			t.Errorf("%q -> %q", in, out)
		}
	}
}

func TestIgnoredRules(t *testing.T) {
	s := &config.Suggest{Rules: map[string]string{"country.email": "c-{id}", "user.email": "u-{id}", "*.name": "n", "user.phone": "{NULL}"}}
	rules := map[string]map[string]config.Rule{
		"*":    {"email": {Pattern: "{KEEP}"}, "name": {Pattern: "other"}},
		"user": {"email": {Pattern: "u-{id}"}, "phone": {Pattern: "{KEEP}"}},
	}
	got := Ignored(s, []string{"country", "user"}, rules)
	want := []string{"rules: country.email", "rules: user.phone"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}
