package suggest

import (
	"strings"
	"testing"

	"go.letkode.cl/cli-kit/i18n"
	"go.letkode.cl/dbanondump/internal/engine"
	"go.letkode.cl/dbanondump/internal/msg"
	"go.letkode.cl/dbanondump/internal/plan"
)

func spanish(t *testing.T) {
	t.Helper()
	msg.Init(i18n.Es)
	t.Cleanup(func() { msg.Init(i18n.En) })
}

func TestMergeErrorInSpanish(t *testing.T) {
	spanish(t)
	_, _, _, err := Merge([]byte("a:\n  x: \"1\"\n---\nb:\n  y: \"2\"\n"), []Entry{{Table: "a", Column: "z", Pattern: "{KEEP}"}})
	if err == nil || !strings.Contains(err.Error(), "documento") || strings.Contains(err.Error(), "more than one") {
		t.Errorf("err = %v", err)
	}
}

func TestUniqueWithoutIdNoteInSpanish(t *testing.T) {
	spanish(t)
	meta := map[string][]engine.Column{"user": {col("email", true)}}
	got, _ := Resolve(engine.MySQL{}, nil, []string{"user"}, nil, meta, nil, []plan.AuditCol{flag("user", "email", false)})
	if len(got) != 1 || !strings.Contains(got[0].Note, "UNIQUE y la tabla no tiene") || strings.Contains(got[0].Note, "and the table") {
		t.Errorf("entries = %+v", got)
	}
}
