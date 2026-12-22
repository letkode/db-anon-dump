package msg

var es = map[string]string{
	"setup.saved":       "Idioma guardado: %s (%s)",
	"setup.unsupported": "idioma no admitido %q (use en o es)",
	"setup.no_terminal": "No hay terminal, así que no se cambió nada. Elija el idioma con: dbanondump setup --lang en|es",
	"setup.ask":         "Idioma [en/es] (por defecto %s): ",
	"setup.invalid":     "%q no es un idioma admitido. Use en o es.",
	"setup.gave_up":     "no se eligió ningún idioma, no se cambió nada",
	"setup.next":        "Siguiente: dbanondump init",
}
