# dbanondump user guide

> [Español](../es/USO.md) · English

This guide explains how to download, configure and use `dbanondump` from start to finish. The
[README](../../README.md) is a summary; the detail is here.

## Contents

1. [What it does and how it works](#1-what-it-does-and-how-it-works)
2. [Requirements, download and installation](#2-requirements-download-and-installation)
3. [First steps](#3-first-steps)
4. [The project files](#4-the-project-files)
5. [`config.yaml`: full reference](#5-configyaml-full-reference)
6. [The password and the `.env` files](#6-the-password-and-the-env-files)
7. [`columns.yaml` and patterns](#7-columnsyaml-and-patterns)
8. [`functions.yaml`](#8-functionsyaml)
9. [Commands and flags](#9-commands-and-flags)
10. [What you see on screen: progress and `--verbose`](#10-what-you-see-on-screen-progress-and---verbose)
11. [Deciding what to anonymise: the audit and `check --suggest`](#11-deciding-what-to-anonymise-the-audit-and-check---suggest)
12. [An empty `columns.yaml` and `--allow-empty`](#12-an-empty-columnsyaml-and---allow-empty)
13. [Structure-only tables: `schema_only`](#13-structure-only-tables-schema_only)
14. [Run logs](#14-run-logs)
15. [Loading the resulting dump](#15-loading-the-resulting-dump)
16. [Exit codes](#16-exit-codes)
17. [Notes per engine](#17-notes-per-engine)
18. [Troubleshooting](#18-troubleshooting)
19. [Security and what not to commit](#19-security-and-what-not-to-commit)
20. [Using it in CI](#20-using-it-in-ci)

---

## 1. What it does and how it works

`dbanondump` copies tables from a SQL database (or from a dump) into a **temporary Docker container**, anonymises
the columns you list in a YAML file and writes a dump ready for development. The container is always destroyed
at the end, even if something fails.

The steps of a `run`, in order:

1. Starts the temporary container with a random password, published only on `127.0.0.1`.
2. Resolves `tables` and downloads **only the structure** of those tables.
3. **Pre-flight** (seconds, before any data moves): checks every pattern against the real structure
   (functions that do not exist, columns that do not exist, type errors, `UNIQUE` columns without an `id`).
   It reports all the errors together (exit code 3).
4. **Audit**: lists the columns that look personal and have no pattern. With `--strict` it is an error.
5. Downloads the data and checks that no pattern produces more characters than the column allows.
6. Anonymises the tables **in parallel**, each with its own check.
7. Writes the dump (no functions or triggers; no partial file if something fails) and destroys the container.

> Use a replica or a **read-only** user on the source: the tool only reads.
> The resulting dump is anonymised but still **internal**: do not publish it.

**A limit you must know:** the tool **only anonymises what is in `columns.yaml`**. A column that is not listed is
copied as it is. That is why `check`, `--strict` and `check --suggest` exist: run them whenever the schema changes
and review the list before sharing a dump.

## 2. Requirements, download and installation

**Requirements**

- **Docker**, installed and running. It is the only thing you need; you do not need Go.
- A **read-only** account on the source database (ideally on a replica). On MySQL/MariaDB, `mysqldump` with
  `--single-transaction` may ask for the global privilege **`RELOAD`** (or `FLUSH_TABLES`) besides `SELECT`; if
  the account does not have it, the extraction fails with `Access denied ... RELOAD or FLUSH_TABLES` (see
  section 18).
- Supported engines: MySQL, MariaDB and PostgreSQL.

**Download.** Every version is published at
`https://github.com/letkode/db-anon-dump/releases/tag/<version>` (versions have no `v` prefix).

| System | File |
|---|---|
| Linux x86-64 | `dbanondump-linux-amd64` |
| Linux ARM64 | `dbanondump-linux-arm64` |
| macOS Apple Silicon | `dbanondump-darwin-arm64` |

With `gh` (it also works if the repository is private, as long as your account has access):

```bash
gh release download <version> --repo letkode/db-anon-dump -p dbanondump-linux-amd64 -p SHA256SUMS
```

Or with `curl` (only if the repository is public):

```bash
base=https://github.com/letkode/db-anon-dump/releases/latest/download   # or .../download/<version>
curl -fLO "$base/dbanondump-linux-amd64" && curl -fLO "$base/SHA256SUMS"
```

**Verify and install**

```bash
grep " dbanondump-linux-amd64$" SHA256SUMS | sha256sum -c -   # on macOS: grep " dbanondump-darwin-arm64$" SHA256SUMS | shasum -a 256 -c -
chmod +x dbanondump-linux-amd64
mkdir -p ~/.local/bin
install -m 0755 dbanondump-linux-amd64 ~/.local/bin/dbanondump
dbanondump version                              # dbanondump <version>
```

On macOS, if the system blocks the binary: `xattr -d com.apple.quarantine dbanondump-darwin-arm64`.

**What is tested in each binary.** `linux-amd64` and `linux-arm64` come from the same code and CI runs them end to
end (MySQL, MariaDB and PostgreSQL, restoring the dump). `darwin-arm64` is only tested on a macOS runner, which has
no Docker: it is built and passes the unit tests, and the binary starts (`version`) and validates a freshly
generated project (`init` + `validate`). **It has not been run against a database on macOS**: if you use it there,
start with a small `check`. A binary for another architecture fails at once with `Exec format error`. The image of
the temporary container (`temp.image`) must exist for your architecture: the official MySQL 8.x, MariaDB and
PostgreSQL images have it for arm64 and amd64, but old versions (for example MySQL 5.7) have no arm64 image.

**Updating.** From version 0.5.0, `dbanondump update` installs the latest signed version (section 9). Earlier
versions do not have that command: install 0.5.0 by hand once, as above.

**Building from source** (only if you need it): `make build` leaves the three binaries in `dist/`. You only
rebuild when the code changes; changing the YAML files never requires it.

## 3. First steps

```bash
dbanondump setup                       # choose your language (once; see section 9)
dbanondump init dump/                  # creates config.yaml, columns.yaml, functions.yaml and .env
$EDITOR dump/config.yaml               # engine, host, user (read-only), database, temporary image
$EDITOR dump/.env                      # the password: DBANONDUMP_SOURCE_PASSWORD='...'
dbanondump validate -c dump/config.yaml           # offline lint: no Docker, no database
dbanondump check --suggest -c dump/config.yaml    # real structure + audit + columns.suggested.yaml
$EDITOR dump/columns.suggested.yaml    # decide, uncomment and rename to columns.yaml
dbanondump check -c dump/config.yaml   # checks the patterns against the real structure
dbanondump run   -c dump/config.yaml   # extracts, anonymises and writes the dump
```

`init` writes the templates in your language (English or Spanish, see `setup` in section 9). `init` refuses to touch
anything if any of the four files already exists (it never leaves half the files). `--force` overwrites them all.
The templates are embedded in the binary, so `init` works on any server without copying anything else.

## 4. The project files

A project is a folder with these files. You pass only `config.yaml` (`-c`), which points to the others:

| File | What it holds | When it changes |
|---|---|---|
| `config.yaml` | engine, source, temporary database, output, tables, logs, audit | per environment |
| `columns.yaml` | which columns are anonymised and how | with the schema (it goes in the PR of each migration) |
| `functions.yaml` | helper SQL functions the patterns can call | almost never |
| `.env` (+ `.env.local`, `.env.<APP_ENV>`...) | the source password | per person or environment; **never goes to git** |

Relative paths are resolved against the folder of `config.yaml`. The files the program generates (`output/`,
`logs/`, `columns.suggested.yaml`) also end up there.

## 5. `config.yaml`: full reference

```yaml
version: 1
engine: mysql                 # mysql | mariadb | postgres. One project = one engine

source:
  host: replica.internal
  port: 3306                  # default 3306 (5432 on postgres)
  user: readonly
  database: myapp
  # password_env: DBANONDUMP_SOURCE_PASSWORD   # name of the variable with the password
  # container_host: host.docker.internal       # host of the source as seen from the container
  # dump_file: ./prod.sql.gz                   # alternative: import a dump instead of connecting

temp:
  image: mysql:8.4            # same major version as the source (default: the engine's one)
  # database: anon_tmp
  # tmpfs: true               # datadir in RAM: faster, uses memory
  # extra_args: ["--innodb-buffer-pool-size=2G"]

output: output/dev-dump-{datetime}.sql.gz   # {datetime} = 20261119-153045 · {date} = 2026-11-19

tables:
  include: ["*"]              # name, glob (user_*) or * for all
  exclude: [mail, audit_*]    # exclusions always win; they are not in the dump
  # schema_only: [app_request]  # included with their structure but WITHOUT rows (section 13)

logs:                         # optional
  dir: logs                   # "" = do not save logs (default: logs)
  keep: 30                    # keeps the N newest (default 0 = all)

audit:                        # optional: fully replaces the built-in lists (see section 11)
  names: [mail, phone, rut, name]
  types: [json, text, longtext]

columns: columns.yaml         # default: columns.yaml next to this file (must exist)
functions: functions.yaml     # default: functions.yaml next to this file (if it exists)
```

| Key | Description |
|---|---|
| `engine` | `mysql`, `mariadb` or `postgres`. Patterns are written in the SQL of that engine. |
| `source.*` | Where the data is read from. Use a read-only account. With `dump_file` no connection or password is needed. |
| `source.container_host` | If the source runs on **this same machine**, use `host.docker.internal`: the container cannot see `localhost`. |
| `temp.image` | Image of the temporary database. Same major version as the source. |
| `temp.tmpfs` | `true` moves the data to RAM: faster, uses memory. |
| `output` | The dump file. A `.gz` suffix compresses it. `{datetime}` (20261119-153045) and `{date}` (2026-11-19) are expanded; the default has `{datetime}` so two runs on the same day do not overwrite each other. It can also be changed with `-o`. |
| `tables` | Which tables to extract (`include`, `exclude`) and which go with structure only (`schema_only`, section 13). Exclusions always win. |
| `logs.dir` / `logs.keep` | Folder and retention of the log of each run (section 14). |
| `audit.names` / `audit.types` | Which columns count as "personal" (section 11). |

An unknown key in `config.yaml` is an error: a typo is never ignored.

## 6. The password and the `.env` files

The source password does **not** go in `config.yaml`. `dbanondump` reads it from `.env` files in the same folder as
`config.yaml` (`init` creates the `.env` from `templates/en/.env.dist` or `templates/es/.env.dist`):

```
DBANONDUMP_SOURCE_PASSWORD='your-password'
```

They are read in this order, and the last one that defines a variable wins:

| File | What for |
|---|---|
| `.env` | base values |
| `.env.local` | your local changes, on top of `.env` |
| `.env.<APP_ENV>` | values of an environment (`.env.dev`, `.env.staging`...) |
| `.env.<APP_ENV>.local` | your local changes for that environment |

- `APP_ENV` is taken from the real environment or, if it is not there, from `.env` / `.env.local`. Without
  `APP_ENV` only `.env` and `.env.local` are read.
- A variable already exported in the environment **always wins** over every file (useful in CI: export it and no
  files are needed).
- Files that do not exist are ignored. A malformed file is an error.
- The name of the variable is changed with `source.password_env`.
- Format `KEY=value`, `#` comments, quotes and `export` (parsed by
  [`joho/godotenv`](https://github.com/joho/godotenv)).
  **Use single quotes** if the password has a `$`: without quotes or with double quotes, `$` starts a variable
  expansion.
- Protect the file: `chmod 600 .env` (`init` already creates it that way).

## 7. `columns.yaml` and patterns

Only what is anonymised; everything else is copied as it is.

```yaml
"*":                          # wildcard: every extracted table that has that column
  ip_address: "192.0.2.{(id % 254) + 1}"
user:
  email: "user-{id}@example.test"
  birthdate: "{MAKEDATE(YEAR(birthdate), 1)}"
  notes: "{NULL}"
  country: "{KEEP}"           # reviewed: it stays as it is
  plain_password:
    pattern: "{NULL}"
    optional: true            # does not fail if the column does not exist in that environment
```

A pattern is text with **SQL expressions between braces**. What is outside is literal; what is inside is copied
as it is and must be valid SQL **of the declared engine**.

| Pattern | Result |
|---|---|
| `user-{id}@example.test` | `user-15@example.test` |
| `+56900{id}` | `+5690015` |
| `{MAKEDATE(YEAR(birthdate), 1)}` | January 1st of the same year (MySQL / MariaDB) |
| `{make_date(EXTRACT(YEAR FROM birthdate)::int, 1, 1)}` | the same on PostgreSQL |
| `{NULL}` | `NULL`; if the column is `NOT NULL`, it uses `''`, `0`, `'{}'`, `false`, `1970-01-01`… depending on the type |
| `{KEEP}` | reviewed: it is left **as it is, with the real data**, and silences the audit |
| `{REGEXP_REPLACE(...)}` | masks e-mails and phone numbers **inside** free text and keeps the rest; see the example in the template |

Rules that apply by themselves:

- **Keeps `NULL`s**: if the original value is `NULL`, it stays `NULL`.
- **Deterministic**: use `{id}` (or another column such as `{user_id}`) so the same datum in two tables matches
  and JOINs keep working. Refer only to columns that are **not anonymised**, or to the column itself.
- **`UNIQUE` text columns**: they are "parked" first (`t-<id>`) so the final value does not collide with a real one.
  It needs an `id` column; if it is missing, the pre-flight reports it.
- **Check**: after every table, the rows that do not match their pattern are counted; it must be `0`.
- **The pattern must be repeatable**: the check evaluates it again on the row already changed, so it has to give the
  same value the second time. It may use `{id}` or other columns you do not anonymise, and its own column only if it
  is **idempotent** (`MAKEDATE(YEAR(birthdate), 1)` yes; `MD5(password)` **no**, because the hash of a hash is
  another value and the check fails with code 6). For a hash use `{MD5(CONCAT(id, ''))}` (`CONCAT` turns the `id`
  into text: PostgreSQL's `md5()` does not accept integers).
- An exact entry (`user.email`) wins over the wildcard (`"*".email`).
- An entry for a table you do **not** extract is ignored; a column that does not exist in a table you do extract is
  an error (a typo would leave the data untreated), unless `optional: true`.

> **Be careful with `{KEEP}`.** It means "I reviewed this column and it is safe". The dump will carry the real
> value. Use it only on columns you really reviewed.

## 8. `functions.yaml`

SQL functions created in the **temporary** database (they are not in the dump) so patterns can call them. Each
`sql` is **a single statement**: `DELIMITER` is not needed, and the program runs `DROP FUNCTION IF EXISTS <name>`
before creating it.

```yaml
- name: fake_rut
  sql: |
    CREATE FUNCTION fake_rut(p_rut BIGINT) RETURNS VARCHAR(12) DETERMINISTIC NO SQL
    BEGIN
        RETURN CONCAT(p_rut, '-', fake_rut_dv(p_rut));
    END
```

The file is optional: if your patterns call no functions of your own, leave it empty (`[]`). On PostgreSQL,
`DROP FUNCTION IF EXISTS <name>` fails if the name has several overloads; use unique names.

## 9. Commands and flags

| Command | What it does |
|---|---|
| `init [dir]` | Writes a sample `config.yaml`, `columns.yaml`, `functions.yaml` and `.env` (`--force` overwrites). |
| `validate` | Offline lint of the files. No Docker or database. |
| `check` | Validates against the real **structure** and audits the columns without a pattern. Loads no data and writes no dump. |
| `run` | Extracts, anonymises, checks and writes the dump. |
| `doctor` | Checks Docker, the project files and the source (read only) and explains how to fix each problem. |
| `update` | Installs the latest signed version. |
| `setup` | Chooses the language (English or Spanish) and saves it in your personal `config.toml`. |
| `config set ui.language en\|es` | Saves the language without asking (same as `setup --lang`). |
| `version` | Shows the version. |

**Common flags**

| Flag | Effect |
|---|---|
| `-c, --config FILE` | `config.yaml` (default `./config.yaml`). |

**`run` and `check`**

| Flag | Effect |
|---|---|
| `-t, --tables LIST` | Comma-separated tables; replaces `tables.include`. `!name` excludes. |
| `-x, --exclude LIST` | Tables or globs to exclude (added to the config). |
| `--from-dump FILE` | Imports this dump (`.sql` / `.sql.gz`) instead of reading the source. |
| `--schema-only LIST` | Tables (names, globs, `*`) that go with structure but no rows; added to `tables.schema_only`. With `'*'` the dump is structure only (section 13). |
| `--strict` | Exits with code 3 if a "personal" column has no pattern. |
| `--log-dir DIR` | Folder of the log of this run. |
| `--no-log` | Does not write a log. |
| `--verbose` | More detail (container, tables, timings). |

**`check` only**

| Flag | Effect |
|---|---|
| `--suggest` | Writes `columns.suggested.yaml` with every flagged column and a commented-out suggestion. |
| `--write` | With `--suggest`: adds the suggestions and your rules to `columns.yaml` (section 11). |

**`run` only**

| Flag | Effect |
|---|---|
| `-o, --output FILE` | Dump file; `.gz` compresses; `{datetime}` and `{date}` are expanded. |
| `--parallel N` | Tables anonymised at the same time (default `min(4, CPUs)`). |
| `--keep-container` | Keeps the temporary container. **It holds real data** until you remove it: `docker rm -f -v <name>`. |
| `--allow-empty` | Allows a `columns.yaml` without rules (section 12). |

Examples:

```bash
dbanondump run -t user,candidate                  # only these tables
dbanondump run -t '*' -x mail,job_offer           # all but these
dbanondump run --from-dump prod.sql.gz            # from a dump instead of the source
dbanondump run -o /tmp/dev.sql.gz --parallel 8
dbanondump check --strict                         # code 3 if there are personal columns without a pattern
```

### `setup`: the language

`dbanondump` speaks English and Spanish: messages, help, run logs and the templates of `init`. Commands, flags,
YAML keys and exit codes are not translated, and errors that come from the database, Docker or Go are shown as
they arrive.

The language is decided in this order (the first one that exists wins):

1. the `DBANONDUMP_LANG` variable (`en` or `es`);
2. `[ui] language` in your personal `config.toml`;
3. the system language;
4. English.

`dbanondump setup` asks for the language and saves it in `~/.config/dbanondump/config.toml` (on Windows,
`%APPDATA%\dbanondump\config.toml`; override it with `DBANONDUMP_USER_CONFIG`):

```toml
[ui]
language = "en"
```

| Flag | Effect |
|---|---|
| `--lang en\|es` | Saves that language without asking. |

Without a terminal and without `--lang`, `setup` waits for nothing: it says what is missing on standard error and
exits with code 2. If it cannot write the file, it exits with 3. The rest of your `config.toml` is kept.

To change the saved language later without any question, use:

```bash
dbanondump config set ui.language es    # or en
```

It does the same as `setup --lang`. `ui.language` is the only key that can be set; any other key, or a language
that is not `en` or `es`, exits with code 2 and changes nothing.

### `doctor`: what fails and how to fix it

`doctor` checks in one pass what usually fails and, for each problem, gives the cause and how to fix it. It
changes nothing.

- Docker: that it is installed and answering, and that there is free space for the temporary container.
- The project: `config.yaml`, `columns.yaml` and `functions.yaml`, and that the source password is defined.
- The source, **read only**: the connection, the tables, that the columns of `columns.yaml` exist, the `RELOAD`
  privilege on MySQL and MariaDB, and the server version on PostgreSQL.

The source password never appears in the output, neither in text nor in JSON.

| Flag | Effect |
|---|---|
| `-c, --config FILE` | `config.yaml` (default `./config.yaml`). |
| `--offline` | Skips everything that touches the source database. |
| `--json` | Writes the findings as JSON. |

It exits with code 6 if there is any error (warnings do not count).

### `update`: updating the program

```bash
dbanondump update --check    # only says whether there is a newer version
dbanondump update            # installs the latest version
```

`update` downloads the latest release from GitHub and, **before installing it**, verifies the signature of
`SHA256SUMS` with a public key built into the program, and the checksum of the binary. If anything does not match,
it installs nothing. If you cannot write in the folder of the program, move the binary to a folder you own (for
example `~/.local/bin`) or run the command with `sudo`.

| Flag | Effect |
|---|---|
| `--check` | Only reports whether there is a newer version. |
| `--force` | Installs the latest even if it is not newer (needed on a development build). |

It exits with code 8 if the update fails. Releases are signed from 0.5.0.

## 10. What you see on screen: progress and `--verbose`

Long steps say what they are doing, so you can tell "working" from "stuck". Everything printed on screen is also in
the [log](#14-run-logs).

```
[dbanondump] starting temporary mysql (mysql:8.4)
[dbanondump] reading the structure of 114 table(s) from replica.internal:3306/myapp (read-only)
[dbanondump]   structure [1/114] access_token
[dbanondump]   structure [2/114] additional_module
[dbanondump]   structure: still on user_info_personal (table 37/114): 40s in this table, 12.3 MB received, 2m10s elapsed
[dbanondump] tables to extract: 114
[dbanondump] pre-flight: checking 12 pattern(s) against the real structure
[dbanondump] extracting the data of 114 table(s)
[dbanondump]   data [1/114 ~0%] access_token
[dbanondump]   data [2/114 ~3%] additional_module
[dbanondump] anonymising 12 table(s) (4 in parallel)
[dbanondump]   anonymising: 3/12 done, working on: user (12s), person (8s)
[dbanondump]   ok  [4/12] user (14.2s)
[dbanondump] writing the dump: output/dev-dump-20261119-153045.sql.gz
[dbanondump]   dump: 120.0 MB so far, 20s elapsed
```

(The text is in your language; the example is in English.)

- **One line per table** when copying the structure and the data: `[n/total] table`. For data, an **approximate**
  percentage is added (`~41%`), computed with the size the database reports per table.
- **A heartbeat every 10 seconds** (`still on ...`): if a table takes long, it says which one, how long it has been
  on it and how many bytes have passed. That shows whether the slow side is the source or the destination.
- **Anonymisation**: each table is printed when it finishes, with its duration and `[n/total]`; the heartbeat says
  which tables are in progress and since when.
- **Importing a dump** (`--from-dump`) and **writing the final dump** show the bytes processed.

**`--verbose`** adds: the container name, the list of tables and how long the temporary database took to be ready.

## 11. Deciding what to anonymise: the audit and `check --suggest`

### The audit

`check` and `run` list the columns that **look personal** and have no pattern in `columns.yaml`. A column "looks
personal" if:

- its **name** matches an expression of `audit.names`, or
- its **type** is in `audit.types` (long text and JSON, because they can hold anything).

Without an `audit:` section, built-in lists are used (`mail`, `phone`, `rut`, `name`, `password`, `token`... and the
types `json`, `text`, `longtext`...). **If the section exists, it fully replaces those lists**: only what you write
is audited. That also works on databases with names in another language (`correo`, `telefono`, `direccion`...).
`dbanondump init` already brings the full list to edit.

```yaml
audit:
  names:                      # regular expressions, case-insensitive, on the column name
    - ^correo$
    - telefono
    - rut|dni
    - ^ip$
  types:                      # types as the database reports them
    - json
    - longtext
```

- If you set `audit:` with only `names`, nothing is audited by type (and the other way round).
- Column names can have spaces or accents (`"Apellido Paterno"`): in `columns.yaml` they go in quotes as a key, and
  in the pattern they are quoted with the identifier quoting of the engine (`` `Apellido Paterno` `` in MySQL,
  `"Apellido Paterno"` in PostgreSQL). `check --suggest` already does it for you.
- The audit is a **help, not a final list**: it does not detect columns whose name does not match (for example
  `plate`, `image`). Review the schema besides the list.
- `{KEEP}` removes a column from the list (you mark it as reviewed).

### `check --suggest`

With many flagged columns, writing them by hand is tedious. `check --suggest` generates
**`columns.suggested.yaml`** next to `config.yaml`:

```yaml
## columns.suggested.yaml -- written by `dbanondump check --suggest`.
## EVERY line below is commented out: nothing is anonymised until you decide.
...
# user:
#   email: "user-{id}@example.test"   ## varchar(255)
#   phone: "+56900{(id % 1000000) + 1000000}"   ## varchar(15): fake mobile number
#   second_phone: "{LEFT(MD5(CONCAT(id, '')), 8)}"   ## varchar(8): column too short for a readable value, so a hash prefix
#   password: "{MD5(CONCAT(id, ''))}"   ## varchar(255): irreversible and unique (built from the id, so the check can repeat it)
#   birthdate: "{MAKEDATE(YEAR(birthdate), 1)}"   ## date: keeps the year, hides the day
#   notes: "{NULL}"   ## text: decide. {NULL} drops the content, {KEEP} leaves it, or mask only e-mails/phones inside it
```

- **Everything is commented out**: nothing is anonymised or approved by itself. It does not touch your
  `columns.yaml`.
- The suggestions come from the **name and type** of the column: e-mail, phone, identity document, name, surname,
  address, birth date, IP, URL, and secrets (irreversible hash). They respect the length of the column; a short
  column gets a hash prefix.
- Free text, JSON, non-text columns and ambiguous names (`name`) carry the note **`decide`**: there is no safe
  automatic suggestion.
- A table without an `id` column gets no patterns based on `id`.
- The columns of `schema_only` tables are not listed or suggested (they have no data).
- If the file already existed, it is overwritten: **rename or copy it before running it again**.

**Recommended flow**

1. `dbanondump check --suggest -c config.yaml`
2. Open `columns.suggested.yaml`: uncomment (remove the leading `# `) what you want and adjust the patterns. Lines
   that start with `##` are notes.
3. Rename it to `columns.yaml`, or copy the lines into your `columns.yaml`.
4. `dbanondump check -c config.yaml`: checks that the patterns run on your engine. Repeat until the list of columns
   without a pattern is the one you expect (or empty with `--strict`).
5. `dbanondump run -c config.yaml`.

### Your own rules and `--write`

`--write` moves the suggestions into `columns.yaml` without editing them by hand. Your decisions go in
`config.yaml`:

```yaml
suggest:
  keep_tables: [country, "cat_*"]            # catalogues: their flagged columns stay {KEEP}
  rules:                                     # "table.column" or "*.column"
    "*.roles": "{KEEP}"
    "user.username": "user-{id}@example.test"
```

```bash
dbanondump check --suggest --write -c ./config.yaml
```

- Precedence: `table.column`, then `*.column`, then `keep_tables`, then the built-in suggestion.
- A rule applies even if the audit does not flag the column.
- The rules, `keep_tables` and the suggestions that anonymise are written **active**. The ambiguous ones (those that
  would end up as `{KEEP}`) go commented out in a block at the end: decide each one with a rule, or move the line
  above the mark (with its table).
- `--write` only inserts lines in `columns.yaml`: what is already there does not change, and if your rule collides
  with an entry in the file you are told. The previous file is kept as `columns.yaml.bak` (`.bak.2`, ... on the
  next ones). With YAML anchors or aliases, or tables on a single `{...}` line, it does not write and says so.
- The result passes the pre-flight before it is written: if it fails, nothing changes.
- Review the `{NULL}`s on JSON configuration columns: they anonymise, but they may break your application.

## 12. An empty `columns.yaml` and `--allow-empty`

A `columns.yaml` without rules is valid, for example while you decide what to anonymise:

- `validate` and `check` accept it and show `WARNING: columns.yaml has no column to anonymise`.
- `run` **refuses** (code 3), because the dump would contain the real data as it is. If that is what you want, pass
  `--allow-empty` (a faithful copy of your database with the same flow, without anonymising).
- Exception: if every table is `schema_only` (`--schema-only '*'`) there is no data to filter and `run` does not ask
  for it (section 13).

## 13. Structure-only tables: `schema_only`

Sometimes a table must **exist** in the development database, but **without its rows** (for example `mail`,
`app_request` or a job queue). With `exclude` the table disappears from the dump and the application fails when it
uses it; with `schema_only` it is there with its `CREATE TABLE`, and empty.

```yaml
tables:
  include: ["*"]
  exclude: [audit_*]                                  # NOT in the dump (not even the structure)
  schema_only: [mail, app_request, upload_file_log]   # they are there, but empty
```

It accepts names, globs (`mail_*`) and `*` (all), like `include` and `exclude`. Also on the command line:

```bash
dbanondump run --schema-only mail,app_request    # it is ADDED to what the config says
dbanondump run --schema-only '*'                 # a structure-only dump (quoted: the shell expands the *)
```

| Configuration | Result |
|---|---|
| `schema_only` missing or `[]` | every table carries data (the usual) |
| `schema_only: [mail, audit_*]` | those stay empty; the others carry data |
| `schema_only: ["*"]` or `--schema-only '*'` | **every** table with structure only |

**Who decides what**

- `include` / `exclude` decide **which tables exist** in the dump, and `exclude` always wins: an excluded table is
  not there even with its structure, even if it is in `schema_only`.
- `schema_only` decides whether the tables that exist carry **data**.
- `--schema-only` is **added** to the list in the config (like `-x` is added to `exclude`), so a typo never takes
  out more data than expected.

**What happens to `schema_only` tables**

- Their data is not downloaded (with `--from-dump`, the dump is imported whole and those tables are emptied
  afterwards).
- They are not anonymised, not audited and do not appear in `check --suggest`: without data there is nothing to
  protect. If `columns.yaml` has patterns for one of them, you are told they will have no effect (the pre-flight
  does validate them).
- The progress of the data is computed only with the tables that carry data.

**A structure-only dump** (when `schema_only` covers all the chosen tables):

- The file has `-schema` in its name (`output/dev-dump-20261119-153045-schema.sql.gz`) so it never overwrites a
  dump with data. With `-o` the exact name you give is used.
- `columns.yaml` can be empty and `run` does not ask for `--allow-empty`, because there is no data to filter.

## 14. Run logs

Every `run` and `check` writes `logs/<command>-<date-time>.log` next to `config.yaml` (for example
`logs/run-20261119-153045.log`), with permissions 600:

- the same lines shown on screen, each with its time;
- the error, if it fails, with the exit code;
- a final summary with the **result**, the **total duration** and the **time of each phase** (temporary database,
  structure, pre-flight, data extraction, anonymisation, dump and cleanup), also if the run fails.

```
---- summary ----
command:  run
result:   OK (exit 0)
started:  2026-11-19 15:30:45
duration: 3m12.4s
phases:
  temporary database     12.3s
  structure              4.1s
  ...
```

- `logs.dir` / `logs.keep` in `config.yaml`, or `--log-dir DIR` / `--no-log` per run.
- `validate` and `init` do not save a log.
- The source password is never written to the log (it is replaced by `***`), but SQL errors may quote pieces of real
  data: that is why the file is 600 and `logs/` goes in `.gitignore`.
- Errors that happen before `config.yaml` is read (a missing or invalid file) only appear on screen.
- If the log cannot be written (permissions, full disk) you are told and the run continues.

## 15. Loading the resulting dump

```bash
gunzip -c output/dev-dump-20261119-153045.sql.gz | docker exec -i <mysql-container> mysql -uroot -p<password> <database>
gunzip -c output/dev-dump-20261119-153045.sql.gz | docker exec -i <pg-container> psql -U postgres -d <database>
```

The dump has no functions or triggers. It is anonymised but still **internal**.

## 16. Exit codes

| Code | Meaning |
|---|---|
| `0` | OK |
| `2` | Wrong usage or invalid file (includes a missing password) |
| `3` | Config or pre-flight problem, `--strict`, or an empty `columns.yaml` in `run` without `--allow-empty` |
| `5` | An anonymisation statement failed |
| `6` | A check failed (a non-deterministic pattern?), or `doctor` found an error |
| `7` | The extraction or the import failed |
| `8` | `update` failed |

`setup` uses `2` (invalid flag, or no terminal and no `--lang`) and `3` (cannot write `config.toml`).

## 17. Notes per engine

| Engine | Default image | Tools | Notes |
|---|---|---|---|
| `mysql` | `mysql:8.0.31` | `mysqldump`, `mysql` | |
| `mariadb` | `mariadb:10.11` | `mariadb-dump`, `mariadb` | JSON columns are `LONGTEXT` with a `CHECK`: if one is `NOT NULL`, write an explicit valid pattern, for example `"{'{}'}"`. |
| `postgres` | `postgres:16` | `pg_dump`, `psql` | Schema `public`. `pg_dump -t` does not follow dependencies: if an extracted table has an FK to a table that is **not** extracted, it cannot be restored. Extract the referenced one too. Patterns use PostgreSQL SQL (`MOD(id, 25)`, `make_date`...). |

## 18. Troubleshooting

| Symptom | What happens and what to do |
|---|---|
| `validate`: `columns.yaml: ...` | Read the message: it names the file and the column with the problem. |
| `check`/`run` takes minutes in the **structure** phase | It is the copy of the schema from the source to the container. The heartbeat shows which table it is on. Try `temp.tmpfs: true` and check the latency to the source; with `--verbose` you see how long each step takes. |
| `the source password must be in the DBANONDUMP_SOURCE_PASSWORD environment variable` | The password is missing: put it in `.env` next to `config.yaml` or export it. Check `source.password_env`. |
| It cannot connect to a source running on your machine | Use `source.container_host: host.docker.internal`. |
| `run` ends with code 3 because of an empty `columns.yaml` | It is the protection of section 12. Add rules, use `--allow-empty`, or `--schema-only '*'` if you only want the structure. |
| `the column does not exist in the database` | A typo, or the column only exists in another environment: mark it `optional: true`. |
| `the pattern ... produces N characters but the column holds M` | The pattern is longer than the column: shorten it or use a prefix (`LEFT(...)`). |
| `check failed ... do not match their pattern` (code 6) | A pattern is not deterministic (for example it uses `RAND()`); make it depend on `{id}`. |
| `mysqldump: Couldn't execute 'FLUSH TABLES': Access denied ... RELOAD or FLUSH_TABLES` | The source account lacks a **global** privilege: having `ALL` on the database is not enough. Give it `RELOAD` (or `FLUSH_TABLES`): `GRANT RELOAD ON *.* TO 'user'@'%';`, or use another account to extract. |
| `WARNING: schema_only "x" matches no extracted table` | That name or glob matches no extracted table: a typo, or the table is excluded or outside `include`. Check the real table names. |
| The **structure** phase is slow although the source answers fast | Almost all the time goes to the temporary MySQL applying the `CREATE TABLE`s. Try `temp.tmpfs: true` (on a 262-table database that phase went from ~10 s to ~3 s). |
| A `dbanondump-...` container is still running | If you used `--keep-container` or killed the process: `docker rm -f -v <name>`. |
| You do not know what is wrong | Run `dbanondump doctor`: it checks Docker, the project and the source, and says how to fix each problem. |

The log (`logs/`) has the detail of every run, including the time of each phase.

## 19. Security and what not to commit

- Use a **read-only** account, ideally on a replica.
- The temporary container uses a random password and listens only on `127.0.0.1`.
- **Do not commit**: `.env`, `.env.local` and any `.env.<something>` (the repository already ignores them, except
  `.env.dist`), `logs/`, `output/` and `dist/`. If your project folder lives inside **another** repository, add
  them to its `.gitignore` too.
- The dump is anonymised but **internal**. Before sharing it, review the list of `check`.
- `--keep-container` leaves real data in a container until you remove it.
- Free texts and JSON that you anonymise with `{NULL}` are lost in the development environment.
- `update` only installs files covered by a signed `SHA256SUMS`, checked with a public key built into the program.

## 20. Using it in CI

In CI you do not need `.env` files: export the password as a secret.

```bash
export DBANONDUMP_SOURCE_PASSWORD="$SECRET"
dbanondump validate -c dump/config.yaml
dbanondump check --strict -c dump/config.yaml     # fails (code 3) if there are unreviewed personal columns
dbanondump run -c dump/config.yaml --no-log
```

`check --strict` on every migration is a good gate: it forces a decision (pattern or `{KEEP}`) on every new column
that looks personal.
