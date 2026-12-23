package config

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

func TestSelectTablesErrorInSpanish(t *testing.T) {
	spanish(t)
	_, err := SelectTables([]string{"a"}, []string{"b"}, nil)
	if err == nil || !strings.Contains(err.Error(), "no existe en el origen") || strings.Contains(err.Error(), "does not exist") {
		t.Errorf("err = %v", err)
	}
}
