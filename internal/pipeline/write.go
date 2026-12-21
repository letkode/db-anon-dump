package pipeline

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/letkode/db-anon-dump/internal/config"
	"github.com/letkode/db-anon-dump/internal/suggest"
)

// writeColumns merges the entries into columns.yaml. check validates the resulting rules; the previous file
// is kept as <path>.bak (.bak.2, ... on later runs).
func writeColumns(o Options, path string, entries []suggest.Entry, check func(map[string]map[string]config.Rule) error) error {
	info, err := os.Stat(path)
	if err != nil {
		return fail(ExitUsage, "cannot read %s: %v", path, err)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return fail(ExitUsage, "cannot read %s: %v", path, err)
	}
	out, added, pending, err := suggest.Merge(old, entries)
	if err != nil {
		return fail(ExitConfig, "%s: %v", path, err)
	}
	if bytes.Equal(out, old) {
		o.logf("--write: nothing new for %s (%d column(s) still pending)", path, pending)
		return nil
	}
	var rules map[string]map[string]config.Rule
	if err := yaml.Unmarshal(out, &rules); err != nil {
		return fail(ExitConfig, "%s: the merged file is not valid: %v", path, err)
	}
	if err := check(rules); err != nil {
		return err
	}
	bak, err := backup(path, old, info.Mode().Perm())
	if err != nil {
		return fail(ExitUsage, "cannot back up %s: %v", path, err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, info.Mode().Perm()); err != nil {
		return fail(ExitUsage, "cannot write %s: %v", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fail(ExitUsage, "cannot write %s: %v", path, err)
	}
	o.logf("--write: %d column(s) added to %s, %d pending at the end of the file (previous version: %s)", added, path, pending, bak)
	return nil
}

// backup saves b next to path without ever replacing an earlier backup.
func backup(path string, b []byte, mode os.FileMode) (string, error) {
	name := path + ".bak"
	for n := 2; ; n++ {
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if errors.Is(err, fs.ErrExist) {
			name = fmt.Sprintf("%s.bak.%d", path, n)
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(b)
		return name, errors.Join(err, f.Close())
	}
}
