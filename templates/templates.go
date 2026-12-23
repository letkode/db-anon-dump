// Package templates embeds the commented *.dist files that `dbanondump init` writes, in English and Spanish.
package templates

import (
	"embed"
	"io/fs"

	"go.letkode.cl/cli-kit/i18n"
)

//go:embed all:en all:es
var all embed.FS

// For returns the templates of a language (English when there are none for it).
func For(l i18n.Lang) fs.FS {
	dir := "en"
	if l == i18n.Es {
		dir = "es"
	}
	sub, err := fs.Sub(all, dir)
	if err != nil {
		panic(err) // the folders are embedded: this cannot happen
	}
	return sub
}

// Files are the names written by `init` (the template name without the ".dist" suffix).
var Files = []string{"config.yaml", "columns.yaml", "functions.yaml", ".env"}
