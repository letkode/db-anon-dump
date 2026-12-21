package pipeline

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/letkode/db-anon-dump/internal/config"
	"github.com/letkode/db-anon-dump/internal/suggest"
)

func TestWriteColumnsNeverOverwritesABackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "columns.yaml")
	if err := os.WriteFile(path, []byte("# original\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := Options{Log: func(string, ...any) {}}
	ok := func(map[string]map[string]config.Rule) error { return nil }
	for _, col := range []string{"a", "b"} {
		e := []suggest.Entry{{Table: "t", Column: col, Pattern: "{NULL}", Active: true}}
		if err := writeColumns(o, path, e, ok); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(path + ".bak"); string(b) != "# original\n" {
		t.Errorf(".bak = %q", b)
	}
	if _, err := os.Stat(path + ".bak.2"); err != nil {
		t.Error("the second run must keep its own backup")
	}
}
