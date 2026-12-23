package pipeline

import (
	"errors"
	"strings"
	"testing"

	"go.letkode.cl/cli-kit/i18n"
	"go.letkode.cl/dbanondump/internal/config"
	"go.letkode.cl/dbanondump/internal/msg"
)

func TestFailAndConfigErrorsInSpanish(t *testing.T) {
	msg.Init(i18n.Es)
	t.Cleanup(func() { msg.Init(i18n.En) })
	var ee *ExitError
	err := fail(ExitConfig, "pipeline.strict", 3)
	if !errors.As(err, &ee) || ee.Code != ExitConfig || ee.Error() != "--strict: 3 columna(s) sin revisar" {
		t.Errorf("fail = %v", err)
	}
	err = Validate(&config.Config{}) // an empty config has problems
	if err == nil || !strings.Contains(err.Error(), "problema(s) encontrado(s)") || strings.Contains(err.Error(), "found") {
		t.Errorf("Validate = %v", err)
	}
}

func TestLogfTranslatesTheKey(t *testing.T) {
	msg.Init(i18n.Es)
	t.Cleanup(func() { msg.Init(i18n.En) })
	var got string
	o := Options{Log: func(format string, a ...any) {
		got = strings.TrimSpace(strings.ReplaceAll(format, "%s", a[0].(string)))
	}}
	o.logf("pipeline.log.removed")
	if got != "contenedor temporal eliminado" {
		t.Errorf("logged %q", got)
	}
}
