package runlog

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.letkode.cl/cli-kit/i18n"
	"go.letkode.cl/dbanondump/internal/msg"
)

func TestSummaryInSpanish(t *testing.T) {
	msg.Init(i18n.Es)
	t.Cleanup(func() { msg.Init(i18n.En) })
	l, err := Open(filepath.Join(t.TempDir(), "logs"), "run", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	l.Close(7, errors.New("boom\nsecond"))
	b, _ := os.ReadFile(l.Path())
	s := string(b)
	for _, want := range []string{"---- resumen ----", "comando:   run", "resultado: ERROR (salida 7)", "error:     boom", "inicio:", "duración:"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, "summary") || strings.Contains(s, "duration") {
		t.Errorf("English left in:\n%s", s)
	}
}
