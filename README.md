# dbanondump

> [Español](README.es.md) · English

Copies tables from a SQL database (or from a dump) into a **temporary Docker container**, anonymises the columns
you list in a YAML file and writes a dump ready for development. The container is always destroyed at the end.

- One static Go binary; the only thing you need on the machine is Docker.
- Three YAML files per project (`config.yaml`, `columns.yaml`, `functions.yaml`) and a `.env` with the password; the
  package knows nothing about your project.
- Engines: **MySQL 8**, **MariaDB** and **PostgreSQL**. It is declared in the YAML (`engine:`).
- English and Spanish: messages, help, run logs and the `init` templates (`dbanondump setup`).

> Use a replica or a **read-only** user on the source: the tool only reads.
> The resulting dump is anonymised but still **internal**: do not publish it.

## Documentation

**[docs/en/USAGE.md](docs/en/USAGE.md)** (also [in Spanish](docs/es/USO.md)) is the full user guide: download and
installation, reference of every file and flag, `.env`, patterns, progress on screen, the audit and
`check --suggest`, logs, troubleshooting and CI. The changes of each version are in [CHANGELOG.md](CHANGELOG.md).

## Quick start

Download the binary from the [latest release](https://github.com/letkode/db-anon-dump/releases) (or build it with
`make build`), verify its checksum and put it on your `PATH` (one block, no source code needed):

```bash
cd "$(mktemp -d)"
base=https://github.com/letkode/db-anon-dump/releases/latest/download
curl -fLO "$base/dbanondump-linux-amd64" && curl -fLO "$base/SHA256SUMS"
grep ' dbanondump-linux-amd64$' SHA256SUMS | sha256sum -c -
mkdir -p ~/.local/bin && install -m 0755 dbanondump-linux-amd64 ~/.local/bin/dbanondump
dbanondump version
dbanondump setup                                   # choose your language: English or Spanish (once)
```

On ARM use `dbanondump-linux-arm64`; on macOS `dbanondump-darwin-arm64` and `shasum -a 256 -c -`. For a specific
version change `latest/download` to `download/<version>` (for example `download/0.3.0`).

From 0.5.0, `dbanondump update` installs the latest signed version (it verifies the signature and the checksum
before replacing the binary); `dbanondump update --check` only tells you whether there is a newer one. Earlier
versions do not have the command: install 0.5.0 by hand once.

The `linux-amd64` and `linux-arm64` binaries are tested end to end in CI (MySQL, MariaDB and PostgreSQL).
`darwin-arm64` is only built, started and used to validate a project on a macOS runner (no Docker, so it does not
run against a database): it is **not tested end to end on macOS**.

```bash
dbanondump init dump/                              # sample config.yaml, columns.yaml, functions.yaml and .env
$EDITOR dump/.env                                  # DBANONDUMP_SOURCE_PASSWORD='...' (NEVER in config.yaml)
dbanondump doctor      -c dump/config.yaml         # what fails (Docker, files, source read only) and how to fix it
dbanondump validate    -c dump/config.yaml         # offline lint: no Docker or database
dbanondump check --suggest -c dump/config.yaml     # real structure + audit + columns.suggested.yaml
                                                   # with --write it also completes columns.yaml
dbanondump check       -c dump/config.yaml         # checks your patterns against the real structure
dbanondump run         -c dump/config.yaml         # extracts, anonymises and writes the dump
```

A project, in one folder:

| File | What it holds |
|---|---|
| `config.yaml` | engine, source, temporary database, output, tables, logs, audit |
| `columns.yaml` | which columns are anonymised and how (**only** what you list; the rest is copied as it is) |
| `functions.yaml` | helper SQL functions for the patterns (optional) |
| `.env` | the source password (the `.env.local` and `.env.<APP_ENV>` layers are also read) |

A pattern is text with SQL between braces: `"user-{id}@example.test"`, `"{NULL}"`, `"{KEEP}"` (reviewed, kept with
the real data). Everything is explained in the guide.

Tables that must exist but without rows: `tables.schema_only: [mail, app_request]` (or `--schema-only mail`);
`--schema-only '*'` writes a structure-only dump. The file is called `dev-dump-<date-time>.sql.gz`
(`...-schema.sql.gz` if it is structure only).

What `run` does, in order: starts the container, downloads the structure, runs the **pre-flight** of the patterns
against the real structure, audits the columns without a pattern, downloads the data, anonymises in parallel with a
check, writes the dump and destroys the container. Meanwhile it shows which table it is processing, and every run
leaves a log with errors and times per phase.

**A limit you must know:** the tool **only anonymises what is in `columns.yaml`**. Run it with `check` (and
`--strict` in CI) every time the schema changes.

## Development (everything in Docker, no Go installed)

```bash
make build         # binaries in dist/
make test          # unit tests
make vet
make tidy          # resolve dependencies (go.mod / go.sum)
make e2e-mysql     # per-engine test: extracts, anonymises and RESTORES the dump into a new database; covers
                   # the "*" wildcard, functions.yaml, the dated name and the failure modes
make e2e-mariadb
make e2e-postgres
make e2e-all
```

CI (`.github/workflows/`): `ci.yml` runs `vet`, `test` and the e2e of each engine on every PR. `release.yml` runs the
tests, builds the binaries and publishes them with their SHA256 checksums, signed (`SHA256SUMS.sig`), when a version
tag without the `v` prefix is pushed (for example `0.1.0`) (`git tag 0.1.0 && git push origin 0.1.0`). No Docker
image is published: the program needs to talk to Docker to start the temporary database, so the binaries are enough.

```
cmd/dbanondump/      CLI (run, check, validate, init, doctor, update, setup, config)
internal/config/     loads and validates the 3 YAML files
internal/msg/        the texts, in English and Spanish
internal/setup/      `setup`: saves the language in the personal config.toml
internal/doctor/     `doctor`: checks Docker, the project and the source
internal/update/     `update`: installs the latest signed release (public key built in)
internal/scaffold/   `init`: writes the starter files
internal/runlog/     one log file per run, with errors and times
internal/suggest/    `check --suggest`: writes columns.suggested.yaml (all commented out)
internal/envfile/    loads the .env, .env.local, .env.<APP_ENV> layers into the process environment
templates/           the *.dist templates, in en/ and es/ (embedded in the binary)
internal/pattern/    "text {expr}" -> SQL
internal/engine/     Dialect interface + MySQL, MariaDB and PostgreSQL
internal/plan/       builds the UPDATE, the check and the audit per table
internal/tempdb/     lifecycle of the container and data streams
internal/pipeline/   orchestrates everything and defines the exit codes
testdata/generic/    schema, fake data and config of each engine, used by the e2e tests
```

## Adding another engine

Implement `engine.Dialect` (quoting, comparison with `NULL`, introspection, dump tools, container image) and
register it in `engine.Get`. `internal/engine/postgres.go` is the most complete example.

## Roadmap

- **SQL Server and Oracle** are not included. Unlike MySQL, MariaDB and PostgreSQL, they have no dump tool that
  produces SQL (`mysqldump` / `pg_dump`): SQL Server needs `bcp` or external scripting and Oracle uses Data Pump
  (binary format). Supporting them requires an exporter of our own in Go (DDL + `INSERT`s from
  `information_schema` / the catalogue), heavy images (SQL Server only on amd64 and ≥ 2 GB of RAM; Oracle with a slow
  start) and accepting their licences. `engine: sqlserver` / `oracle` returns an explicit error today.
  Decision: not implemented for now (infrequent use and high cost; unmeasured estimate: between one and two and a
  half weeks for both). If a real need appears, **start with the "in place" mode** described below and not with the
  exporter of our own.
- **"In place" mode** (idea, not implemented): it does not extract or dump. It anonymises a database that already
  exists and is disposable: you (or a DBA) restore your native backup (`.bak`, `.dmp`…) in a separate instance, the
  tool runs the pre-flight, anonymises and checks, and you make the final dump with the engine's native tool. It
  only needs the dialect (SQL generation, catalogue and driver), without an exporter: about 2 to 4 days per engine
  (estimate). It would also serve MySQL, MariaDB and PostgreSQL when you already have a disposable copy.
- Parallel extraction per table (today it is a single consistent dump).

## Limitations

- `--from-dump` imports the whole dump (it needs disk for everything) and then discards what was not asked for.
- For a source on your machine use `source.container_host: host.docker.internal`.
- Free texts and JSON that you anonymise with `{NULL}` are lost in the development environment.
