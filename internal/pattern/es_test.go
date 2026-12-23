package pattern

import (
	"strings"
	"testing"

	"go.letkode.cl/cli-kit/i18n"
	"go.letkode.cl/dbanondump/internal/msg"
)

func spanish(t *testing.T) {
	t.Helper()
	msg.Init(i18n.Es)
	t.Cleanup(func() { msg.Init(i18n.En) })
}

func TestParseErrorInSpanish(t *testing.T) {
	spanish(t)
	_, err := Parse("a}", func(s string) string { return "'" + s + "'" })
	if err == nil || !strings.Contains(err.Error(), "posición 2") || strings.Contains(err.Error(), "unmatched") {
		t.Errorf("err = %v", err)
	}
}
