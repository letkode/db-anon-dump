package msg

var en = map[string]string{
	"setup.saved":       "Language saved: %s (%s)",
	"setup.unsupported": "unsupported language %q (use en or es)",
	"setup.no_terminal": "No terminal, so nothing was changed. Choose the language with: dbanondump setup --lang en|es",
	"setup.ask":         "Language [en/es] (default %s): ",
	"setup.invalid":     "%q is not a supported language. Use en or es.",
	"setup.gave_up":     "no language chosen, nothing was changed",
	"setup.next":        "Next: dbanondump init",
}
