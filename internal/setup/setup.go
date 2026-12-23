// Package setup saves the personal preferences of the person using dbanondump (for now, the language).
package setup

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.letkode.cl/cli-kit/i18n"
	"go.letkode.cl/cli-kit/userconfig"
	"go.letkode.cl/dbanondump/internal/msg"
)

// ErrNoTerminal is returned when there is no terminal to ask and no --lang: nothing was chosen.
var ErrNoTerminal = errors.New("no terminal")

// WriteError is returned when the personal config.toml cannot be found or written.
type WriteError struct{ Err error }

func (e *WriteError) Error() string { return e.Err.Error() }
func (e *WriteError) Unwrap() error { return e.Err }

// Options of Run.
type Options struct {
	Lang     string // --lang: save this language without asking
	Terminal bool   // whether stdin is a terminal, so it can ask
	In       io.Reader
	Out      io.Writer
	Err      io.Writer // where the guidance of a failed setup goes; Out when nil
	Getenv   func(string) string
}

// Run saves the language in the personal config.toml.
func Run(o Options) error {
	path, err := userconfig.Path("dbanondump", o.Getenv("DBANONDUMP_USER_CONFIG"))
	if err != nil {
		return &WriteError{err}
	}
	var lang i18n.Lang
	switch {
	case o.Lang != "":
		l, ok := i18n.Parse(o.Lang)
		if !ok {
			return errors.New(msg.T("setup.unsupported", o.Lang))
		}
		lang = l
	case !o.Terminal:
		w := o.Err
		if w == nil {
			w = o.Out
		}
		if _, err := fmt.Fprintln(w, msg.T("setup.no_terminal")); err != nil {
			return err
		}
		return ErrNoTerminal
	default:
		if lang, err = ask(o, path); err != nil {
			return err
		}
	}
	if err := userconfig.SetLanguage(path, lang); err != nil {
		return &WriteError{err}
	}
	msg.Init(lang) // the rest of the output is already in the language just chosen
	_, err = fmt.Fprintf(o.Out, "%s\n%s\n", msg.T("setup.saved", string(lang), path), msg.T("setup.next"))
	return err
}

// ask offers the language of the system, or the one saved before, and takes the answer. A wrong answer is
// asked once more.
func ask(o Options, path string) (i18n.Lang, error) {
	saved, _ := userconfig.Load(path)
	hint := i18n.Resolve("", saved.Language, i18n.SystemLang(o.Getenv))
	in := bufio.NewReader(o.In)
	for try := 0; try < 2; try++ {
		fmt.Fprint(o.Out, msg.T("setup.ask", string(hint)))
		line, err := in.ReadString('\n')
		if err != nil && strings.TrimSpace(line) == "" {
			break // the input ended (Ctrl-D, /dev/null): nothing was chosen
		}
		if answer := strings.TrimSpace(line); answer == "" {
			return hint, nil
		} else if l, ok := i18n.Parse(answer); ok {
			return l, nil
		}
		fmt.Fprintln(o.Out, msg.T("setup.invalid", strings.TrimSpace(line)))
	}
	return "", errors.New(msg.T("setup.gave_up"))
}
