package templates

import (
	"io/fs"
	"strings"
	"testing"

	"go.letkode.cl/cli-kit/i18n"
)

// stripComment removes a trailing comment: a "#" outside quotes, after a space.
func stripComment(line string) string {
	var quote rune
	escaped := false
	for i, r := range line {
		switch {
		case escaped:
			escaped = false
		case quote == '"' && r == '\\':
			escaped = true
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case r == '#' && i > 0 && (line[i-1] == ' ' || line[i-1] == '\t'):
			return strings.TrimRight(line[:i], " \t")
		}
	}
	return line
}

// code is the file without comments: what the program reads.
func code(t *testing.T, fsys fs.FS, name string) string {
	t.Helper()
	b, err := fs.ReadFile(fsys, name+".dist")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		out = append(out, stripComment(line))
	}
	return strings.Join(out, "\n")
}

// A "#" inside quotes is a value, not a comment: a difference there is a difference in the code.
func TestStripCommentKeepsQuotedHash(t *testing.T) {
	for in, want := range map[string]string{
		`a: 1   # note`:        `a: 1`,
		`a: "x # y"  # note`:   `a: "x # y"`,
		`a: 'x # y'`:           `a: 'x # y'`,
		`a: "x \" # y" # note`: `a: "x \" # y"`,
	} {
		if got := stripComment(in); got != want {
			t.Errorf("stripComment(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBothLanguagesHaveTheSameCode(t *testing.T) {
	for _, name := range Files {
		if en, es := code(t, For(i18n.En), name), code(t, For(i18n.Es), name); en != es {
			t.Errorf("%s: the Spanish template differs from the English one in more than comments", name)
		}
	}
}

func TestUnknownLanguageGetsEnglish(t *testing.T) {
	if _, err := fs.ReadFile(For(i18n.Lang("xx")), "config.yaml.dist"); err != nil {
		t.Error(err)
	}
}
