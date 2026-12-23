// Package scaffold writes the starter configuration files into a folder.
package scaffold

import (
	"io/fs"
	"os"
	"path/filepath"

	"go.letkode.cl/cli-kit/i18n"
	"go.letkode.cl/dbanondump/internal/msg"
	"go.letkode.cl/dbanondump/templates"
)

// Write creates config.yaml, columns.yaml, functions.yaml and .env in dir (created if needed) from the embedded
// templates. Without force it refuses to touch anything if any of the files already exists, so a partial
// scaffold is never left behind. It returns the files it wrote.
func Write(dir string, force bool, l i18n.Lang) ([]string, error) {
	if !force {
		var existing []string
		for _, name := range templates.Files {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				existing = append(existing, name)
			}
		}
		if len(existing) > 0 {
			return nil, msg.Err("scaffold.exist", existing, dir)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var written []string
	for _, name := range templates.Files {
		body, err := fs.ReadFile(templates.For(l), name+".dist")
		if err != nil {
			return written, err
		}
		path := filepath.Join(dir, name)
		mode := os.FileMode(0o644)
		if name == ".env" {
			mode = 0o600 // holds the password
		}
		if err := os.WriteFile(path, body, mode); err != nil {
			return written, err
		}
		written = append(written, path)
	}
	return written, nil
}
