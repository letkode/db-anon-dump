package engine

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

func TestUnknownEngineInSpanish(t *testing.T) {
	spanish(t)
	_, err := Get("nope")
	if err == nil || !strings.Contains(err.Error(), "desconocido") || strings.Contains(err.Error(), "unknown") {
		t.Errorf("err = %v", err)
	}
}
