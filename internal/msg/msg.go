// Package msg holds the user-facing texts of dbanondump in English and Spanish, and the active language.
package msg

import (
	"errors"
	"fmt"

	"go.letkode.cl/cli-kit/i18n"
	"go.letkode.cl/cli-kit/userconfig"
)

var (
	en = join(enCmd, enRun, enLib)
	es = join(esCmd, esRun, esLib)
)

var tables = i18n.Tables{i18n.En: en, i18n.Es: es}

// join merges text tables; a key in two of them is a mistake and panics at start-up.
func join(parts ...map[string]string) map[string]string {
	all := map[string]string{}
	for _, p := range parts {
		for k, v := range p {
			if _, dup := all[k]; dup {
				panic(fmt.Sprintf("msg: duplicate key %q", k))
			}
			all[k] = v
		}
	}
	return all
}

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

// Err is an error whose text is the translated message of a key.
func Err(key string, args ...any) error { return errors.New(T(key, args...)) }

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
