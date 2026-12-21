package config

import (
	"strings"
	"testing"
)

const suggestBlock = `
suggest:
  keep_tables: [course, "sii_*"]
  rules:
    "*.roles": "{KEEP}"
    "user.username": "user-{id}@example.test"
    "contacts.Apellido Paterno": "x-{id}"
`

func TestSuggestSection(t *testing.T) {
	c, err := Load(project(t, map[string]string{"config.yaml": goodConfig + suggestBlock, "columns.yaml": ""}))
	if err != nil {
		t.Fatal(err)
	}
	if errs := c.Validate(); len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if c.Suggest == nil || len(c.Suggest.KeepTables) != 2 || c.Suggest.Rules["user.username"] != "user-{id}@example.test" {
		t.Errorf("suggest not decoded: %+v", c.Suggest)
	}
}

func TestSuggestSectionErrors(t *testing.T) {
	bad := `
suggest:
  keep_tables: ["!course"]
  rules:
    username: "x"
    "user.": "x"
    "user.email": "{unclosed"
`
	c, err := Load(project(t, map[string]string{"config.yaml": goodConfig + bad, "columns.yaml": ""}))
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, e := range c.Validate() {
		all = append(all, e.Error())
	}
	got := strings.Join(all, "\n")
	for _, want := range []string{`"!course"`, `"username"`, `"user."`, "user.email"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}
