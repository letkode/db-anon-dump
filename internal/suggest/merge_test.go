package suggest

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

var entries = []Entry{
	{Table: "user", Column: "email", Pattern: "user-{id}@example.test", Active: true},
	{Table: "user", Column: "name", Pattern: "{KEEP}", Note: "decide"},
	{Table: "contacts", Column: "Apellido Paterno", Pattern: "A{id}", Active: true},
}

func decode(t *testing.T, b []byte) map[string]map[string]any {
	t.Helper()
	var doc map[string]map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	return doc
}

func TestMergeEmpty(t *testing.T) {
	for _, in := range []string{"", "{}\n", "# mine\n", "# mine\n{}\n"} {
		out, added, pending, err := Merge([]byte(in), entries)
		if err != nil || added != 2 || pending != 1 {
			t.Fatalf("%q: %d %d %v", in, added, pending, err)
		}
		doc := decode(t, out)
		if doc["user"]["email"] != "user-{id}@example.test" || doc["contacts"]["Apellido Paterno"] != "A{id}" || doc["user"]["name"] != nil {
			t.Errorf("%q: %v", in, doc)
		}
		if strings.HasPrefix(in, "# mine") && !strings.Contains(string(out), "# mine") {
			t.Errorf("comment lost:\n%s", out)
		}
		if !strings.Contains(string(out), `#   name: "{KEEP}"`) {
			t.Errorf("pending line missing:\n%s", out)
		}
	}
}

func TestMergeKeepsExisting(t *testing.T) {
	in := "# header\nuser:\n  # why\n  email: \"mine-{id}\"\n  plain:\n    pattern: \"{NULL}\"\n    optional: true\n"
	out, added, _, err := Merge([]byte(in), entries)
	if err != nil || added != 1 {
		t.Fatalf("%d %v", added, err)
	}
	for _, want := range []string{"# header", "# why", `email: "mine-{id}"`, "optional: true"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
}

func TestMergeIsStable(t *testing.T) {
	first, _, _, err := Merge(nil, entries)
	if err != nil {
		t.Fatal(err)
	}
	// on the second run the active columns already have a rule, so only the pending one is offered again
	second, added, _, err := Merge(first, entries[1:2])
	if err != nil || added != 0 || string(second) != string(first) {
		t.Errorf("%v %d\n--- first\n%s--- second\n%s", err, added, first, second)
	}
	// once nothing is pending the block goes away
	third, _, _, err := Merge(first, nil)
	if err != nil || strings.Contains(string(third), pendingMarker) {
		t.Errorf("%v\n%s", err, third)
	}
}

func TestMergeRefusesToDropEdits(t *testing.T) {
	first, _, _, err := Merge(nil, entries)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(first), `#   name: "{KEEP}"`, `  name: "N{id}"`, 1)
	if _, _, _, err := Merge([]byte(edited), nil); err == nil {
		t.Error("an uncommented line inside the pending block must not be silently discarded")
	}
}

func TestMergeRejectsNonMapping(t *testing.T) {
	if _, _, _, err := Merge([]byte("- a\n"), entries); err == nil {
		t.Error("expected an error")
	}
}
