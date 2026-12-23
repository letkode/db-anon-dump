package scaffold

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

func TestExistingFilesErrorInSpanish(t *testing.T) {
	spanish(t)
	dir := t.TempDir()
	if _, err := Write(dir, false, i18n.Es); err != nil {
		t.Fatal(err)
	}
	_, err := Write(dir, false, i18n.Es)
	if err == nil || !strings.Contains(err.Error(), "ya existen") || strings.Contains(err.Error(), "already exist") {
		t.Errorf("err = %v", err)
	}
}
