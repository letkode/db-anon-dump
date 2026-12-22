package msg

var en = map[string]string{
	"setup.saved":          "Language saved: %s (%s)",
	"setup.unsupported":    "unsupported language %q (use en or es)",
	"setup.no_terminal":    "No terminal, so nothing was changed. Choose the language with: dbanondump setup --lang en|es",
	"setup.ask":            "Language [en/es] (default %s): ",
	"setup.invalid":        "%q is not a supported language. Use en or es.",
	"setup.gave_up":        "no language chosen, nothing was changed",
	"setup.next":           "Next: dbanondump init",
	"update.failed":        "could not update: %s (you can download the program from %s)",
	"update.unsupported":   "there is no release file for %s",
	"update.dev_build":     "this is a development build (%s): use --force to install %s",
	"update.up_to_date":    "You already have the latest version (%s).",
	"update.new_available": "A new version is available: %s (you have %s). Install it with: dbanondump update",
	"update.updated":       "Updated from %s to %s (%s).",
	"update.no_permission": "cannot write %s: install dbanondump in a folder you own, such as ~/.local/bin, or run the update with sudo",
}
