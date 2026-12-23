package templates

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"go.letkode.cl/cli-kit/i18n"
)

var inlineComment = regexp.MustCompile(`\s+#.*$`)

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
		out = append(out, inlineComment.ReplaceAllString(line, ""))
	}
	return strings.Join(out, "\n")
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
