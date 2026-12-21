# Reglas de sugerencia y `check --suggest --write`

## Intención
Generar un `columns.yaml` utilizable sin scripts externos. Hoy `--suggest` deja cientos de líneas
comentadas, y en el primer proyecto real hubo que escribir un script en Python para activarlas.

## Objetivos / no objetivos
- Las decisiones de cada proyecto viven en su `config.yaml`; el programa sigue sin saber nada del proyecto.
- El resultado nunca deja datos reales "revisados" sin una regla explícita de la persona.
- No se cambia cómo se anonimiza, ni se añaden heurísticas de ningún proyecto.

## Enfoques
- **A (elegido):** reglas en `config.yaml` y el comando escribe `columns.yaml`. Sirve desde la primera ejecución.
- B: solo fusionar columnas nuevas, sin reglas. Menos código, pero la primera revisión es manual.

## Diseño

```yaml
suggest:
  keep_tables: [course, "sii_*"]          # nombres o globs: sus columnas marcadas quedan {KEEP}
  rules:
    "*.roles": "{KEEP}"
    "user.username": "user-{id}@example.test"
```

- Precedencia: `tabla.columna` > `*.columna` > `keep_tables` > sugerencia interna.
- Las reglas se aplican también a `columns.suggested.yaml`.
- `check --suggest --write` escribe en `columns.yaml`:
  - **Activas:** las que vienen de una regla o `keep_tables`, y las sugerencias internas que anonimizan.
  - **Comentadas:** las que la sugerencia interna dejaría en `{KEEP}` (ambiguas). Siguen saliendo en la
    auditoría hasta que la persona decida.
- Lo que ya está en `columns.yaml` (entradas y comentarios) no se modifica; solo se añade lo que falta.
- Antes de escribir se guarda `columns.yaml.bak`.
- `--write` sin `--suggest` es un error de uso. Sin `--write`, nada cambia salvo que las reglas se aplican.
- Una regla con SQL inválido la detecta el pre-vuelo existente, como cualquier patrón.

## En la misma versión (0.4.0)
- Imagen por defecto de MySQL: `mysql:8.0.31`. La 8.0.32 ejecuta `FLUSH TABLES WITH READ LOCK` y RDS lo niega
  (comprobado: 8.0.32 lo ejecuta y 8.0.31 no).
- Ocultar los `unexpected EOF` del arranque también con `--verbose`.

## A criterio de quien implementa
Formato de las líneas comentadas dentro de `columns.yaml` y cómo preservar comentarios al fusionar.

## Verificación
Tests unitarios de precedencia, fusión y archivo vacío; e2e de los tres motores con `--write` seguido de `run`.
