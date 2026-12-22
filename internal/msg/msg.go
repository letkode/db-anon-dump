// Package msg holds the user-facing texts of dbanondump in English and Spanish, and the active language.
package msg

import (
	"github.com/letkode/go-cli-kit/i18n"
	"github.com/letkode/go-cli-kit/userconfig"
)

var tables = i18n.Tables{i18n.En: en, i18n.Es: es}

var (
	catalog = i18n.New(tables)
	current = i18n.En
)

// Init sets the language of every text. Without it (for example in tests) the language is English.
func Init(l i18n.Lang) { current = l }

// Lang is the active language.
func Lang() i18n.Lang { return current }

// T returns the text of a key in the active language, formatted with args.
func T(key string, args ...any) string { return catalog.For(current).T(key, args...) }

// Resolve picks the language: DBANONDUMP_LANG, then [ui] language of the personal config.toml
// (DBANONDUMP_USER_CONFIG changes its path), then the system language, then English. When the file cannot be
// read it still returns the language that the rest of the order gives, with the error.
func Resolve(getenv func(string) string) (i18n.Lang, error) {
	var saved string
	var loadErr error
	if path, err := userconfig.Path("dbanondump", getenv("DBANONDUMP_USER_CONFIG")); err == nil {
		s, err := userconfig.Load(path)
		saved, loadErr = s.Language, err
	}
	return i18n.Resolve(getenv("DBANONDUMP_LANG"), saved, i18n.SystemLang(getenv)), loadErr
}
