package msg

var es = map[string]string{
	"setup.saved":          "Idioma guardado: %s (%s)",
	"setup.unsupported":    "idioma no admitido %q (use en o es)",
	"setup.no_terminal":    "No hay terminal, así que no se cambió nada. Elija el idioma con: dbanondump setup --lang en|es",
	"setup.ask":            "Idioma [en/es] (por defecto %s): ",
	"setup.invalid":        "%q no es un idioma admitido. Use en o es.",
	"setup.gave_up":        "no se eligió ningún idioma, no se cambió nada",
	"setup.next":           "Siguiente: dbanondump init",
	"update.failed":        "no se pudo actualizar: %s (puede descargar el programa desde %s)",
	"update.unsupported":   "no hay un archivo de la versión para %s",
	"update.dev_build":     "esta es una compilación de desarrollo (%s): use --force para instalar la %s",
	"update.up_to_date":    "Ya tiene la última versión (%s).",
	"update.new_available": "Hay una versión nueva: %s (tiene la %s). Instálela con: dbanondump update",
	"update.updated":       "Actualizado de la %s a la %s (%s).",
	"update.no_permission": "no se puede escribir %s: instale dbanondump en una carpeta suya, como ~/.local/bin, o ejecute la actualización con sudo",
}
