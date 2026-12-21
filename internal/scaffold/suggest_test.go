package scaffold

import (
	"path/filepath"
	"testing"

	"github.com/letkode/db-anon-dump/internal/config"
)

// The section must be visible in a new project, and empty: an example rule would be applied for real.
func TestInitWritesAnEmptySuggestSection(t *testing.T) {
	dir := t.TempDir()
	if _, err := Write(dir, false); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Suggest == nil || len(c.Suggest.KeepTables) != 0 || len(c.Suggest.Rules) != 0 {
		t.Errorf("suggest = %+v", c.Suggest)
	}
}
