// dbanondump copies tables from a SQL database into a throwaway container, anonymises the columns listed
// in columns.yaml and writes a development dump.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	kitdoctor "go.letkode.cl/cli-kit/doctor"
	"go.letkode.cl/dbanondump/internal/config"
	"go.letkode.cl/dbanondump/internal/doctor"
	"go.letkode.cl/dbanondump/internal/msg"
	"go.letkode.cl/dbanondump/internal/pipeline"
	"go.letkode.cl/dbanondump/internal/runlog"
	"go.letkode.cl/dbanondump/internal/scaffold"
	"go.letkode.cl/dbanondump/internal/setup"
	"go.letkode.cl/dbanondump/internal/update"
	"golang.org/x/term"
)

var version = "dev" // set at build time: -ldflags "-X main.version=..."

const usage = `dbanondump - extract tables into a throwaway database, anonymise them, write a dev dump

Usage:
  dbanondump init     [dir]     write starter config.yaml, columns.yaml, functions.yaml and .env (default: .)
  dbanondump run      [flags]   extract, anonymise and write the dump
  dbanondump check    [flags]   validate against the real structure and list personal-looking columns
                                without a pattern (loads no data, writes nothing)
  dbanondump validate [flags]   offline lint of the config file (no Docker, no database)
  dbanondump doctor   [flags]   check Docker, the project files and the source, and explain how to fix each
                                problem (changes nothing; reads the source read only)
  dbanondump update   [flags]   install the latest signed release
  dbanondump setup    [flags]   choose your language (saved in your personal config.toml)
  dbanondump version

doctor flags:
  -c, --config FILE     config.yaml (default ./config.yaml)
      --offline         skip everything that touches the source database
      --json            write the findings as JSON

update flags:
      --check           only say whether there is a newer version
      --force           install the latest release even if it is not newer (needed for development builds)

setup flags:
      --lang en|es      save this language without asking

init flags:
      --force           overwrite the files if they already exist

Common flags:
  -c, --config FILE     config.yaml (default ./config.yaml); it points to columns.yaml and functions.yaml

run / check flags:
  -t, --tables LIST     comma-separated table specs, overrides tables.include ('!name' excludes)
  -x, --exclude LIST    comma-separated tables/globs to exclude (added to the config)
      --from-dump FILE  import this dump (.sql / .sql.gz) instead of reading the source
      --schema-only LIST comma-separated table specs dumped with their structure only (no rows); added to
                        tables.schema_only. '*' = every table: a structure-only dump (quote it: '*')
      --strict          exit 3 if a personal-looking column has no pattern
      --log-dir DIR     folder for the run log (default: logs/ next to config.yaml, see logs: in config.yaml)
      --no-log          do not write a run log
      --verbose         extra detail (container, tables, timings)

check flags:
      --suggest         write columns.suggested.yaml: every flagged column with a commented-out suggestion
      --write           with --suggest: add to columns.yaml the suggestions that anonymise and your
                        suggest: rules; the rest stays commented out (keeps a columns.yaml.bak)

run flags:
      --allow-empty     allow a columns.yaml with no rule (the dump then keeps the real data)
  -o, --output FILE     output dump; '.gz' compresses it; {date} / {datetime} are expanded
                        (default: output in config.yaml)
      --parallel N      tables anonymised at the same time (default min(4, CPUs))
      --keep-container  keep the temporary container (it holds REAL data until you remove it)

Exit codes: 0 ok | 2 usage | 3 config / pre-flight problem, --strict, or setup cannot write | 5 anonymisation failed
            6 a check failed (check, doctor) | 7 extraction or import failed | 8 update failed
`

func main() {
	os.Exit(run(os.Args[1:]))
}

func logf(format string, a ...any) { fmt.Fprintf(os.Stderr, "[dbanondump] "+format+"\n", a...) }

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return pipeline.ExitUsage
	}
	cmd, rest := args[0], args[1:]
	lang, err := msg.Resolve(os.Getenv)
	if err != nil {
		logf("warning: cannot read your personal config.toml: %v", err)
	}
	msg.Init(lang)
	switch cmd {
	case "-h", "--help", "help":
		fmt.Print(usage)
		return 0
	case "version", "--version":
		fmt.Println("dbanondump", version)
		return 0
	case "init":
		return runInit(rest)
	case "setup":
		return runSetup(rest)
	case "update":
		return runUpdate(rest)
	case "doctor":
		return runDoctor(rest, os.Stdout, doctor.DefaultDeps())
	case "run", "check", "validate":
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", cmd, usage)
		return pipeline.ExitUsage
	}

	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	var (
		cfgPath, tables, exclude, fromDump, output, logDir    string
		schemaOnly                                            string
		parallel                                              int
		strict, keep, noLog, verbose, suggestCols, allowEmpty bool
		writeCols                                             bool
	)
	for _, n := range []string{"c", "config"} {
		fs.StringVar(&cfgPath, n, "config.yaml", "config file")
	}
	if cmd != "validate" {
		for _, n := range []string{"t", "tables"} {
			fs.StringVar(&tables, n, "", "table specs")
		}
		for _, n := range []string{"x", "exclude"} {
			fs.StringVar(&exclude, n, "", "excluded tables")
		}
		fs.StringVar(&fromDump, "from-dump", "", "dump file")
		fs.StringVar(&schemaOnly, "schema-only", "", "tables dumped with structure only")
		fs.BoolVar(&strict, "strict", false, "fail on unreviewed columns")
		fs.StringVar(&logDir, "log-dir", "", "folder for the run log")
		fs.BoolVar(&noLog, "no-log", false, "do not write a run log")
		fs.BoolVar(&verbose, "verbose", false, "extra detail")
	}
	if cmd == "check" {
		fs.BoolVar(&suggestCols, "suggest", false, "write columns.suggested.yaml from the audit")
		fs.BoolVar(&writeCols, "write", false, "with --suggest: add the suggestions to columns.yaml")
	}
	if cmd == "run" {
		fs.BoolVar(&allowEmpty, "allow-empty", false, "allow a columns.yaml with no rule")
		for _, n := range []string{"o", "output"} {
			fs.StringVar(&output, n, "", "output file")
		}
		fs.IntVar(&parallel, "parallel", 0, "parallel tables")
		fs.BoolVar(&keep, "keep-container", false, "keep the container")
	}
	if err := fs.Parse(rest); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return pipeline.ExitUsage
	}

	if writeCols && !suggestCols {
		logf("ERROR: --write needs --suggest")
		return pipeline.ExitUsage
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		logf("ERROR: %v", err)
		return pipeline.ExitUsage
	}
	if cmd == "validate" {
		if err := pipeline.Validate(cfg); err != nil {
			logf("ERROR: %v", err)
			return exitCode(err)
		}
		for _, w := range cfg.Warnings() {
			logf("WARNING: %s", w)
		}
		logf("%s is valid (engine: %s, %d table(s) with patterns, %d function(s))", cfgPath, cfg.Engine, len(cfg.Rules), len(cfg.Funcs))
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// the driver logs every failed connection attempt while the temporary database boots: never useful
	_ = mysqldriver.SetLogger(log.New(io.Discard, "", 0))

	// run log: logs/<command>-<datetime>.log with everything printed here, the error and the durations
	lg := logf
	var rl *runlog.Log
	dir := cfg.LogDir()
	if logDir != "" {
		dir = logDir
	}
	if !noLog && dir != "" {
		var err error
		rl, err = runlog.Open(dir, cmd, time.Now(), "dbanondump "+version+" "+cmd+" "+strings.Join(rest, " "))
		if err != nil {
			logf("warning: cannot write the run log in %s: %v (continuing without it)", dir, err)
		} else {
			rl.SetSecrets(func() []string { return []string{os.Getenv(cfg.Source.PasswordEnv)} })
			if err := runlog.Prune(dir, cfg.Logs.Keep); err != nil {
				logf("warning: cannot prune old logs in %s: %v", dir, err)
			}
			lg = func(format string, a ...any) { logf(format, a...); rl.Logf(format, a...) }
		}
	}

	opts := pipeline.Options{
		Tables: split(tables), Exclude: split(exclude), FromDump: fromDump, Output: output,
		Parallel: parallel, Keep: keep, Strict: strict, CheckOnly: cmd == "check", Log: lg, Phase: rl.Phase,
		Verbose: verbose, Suggest: suggestCols, Write: writeCols, AllowEmpty: allowEmpty, SchemaOnly: split(schemaOnly),
	}
	code := 0
	runErr := pipeline.Run(ctx, cfg, opts)
	if runErr != nil {
		lg("ERROR: %v", runErr)
		code = exitCode(runErr)
	}
	rl.Close(code, runErr)
	if rl != nil {
		logf("log: %s", rl.Path())
	}
	return code
}

// runDoctor checks the environment. Usage: dbanondump doctor [-c FILE] [--offline] [--json]
func runDoctor(args []string, out io.Writer, deps doctor.Deps) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var cfgPath string
	for _, n := range []string{"c", "config"} {
		fs.StringVar(&cfgPath, n, "config.yaml", "config file")
	}
	offline := fs.Bool("offline", false, "skip everything that touches the source database")
	asJSON := fs.Bool("json", false, "write the findings as JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return pipeline.ExitUsage
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	report := doctor.Run(ctx, doctor.Options{ConfigPath: cfgPath, Offline: *offline, Deps: deps})
	var err error
	if *asJSON {
		err = report.WriteJSON(out)
	} else {
		err = report.WriteText(out, kitdoctor.LabelsFor(msg.Lang()))
	}
	if err != nil {
		logf("ERROR: %v", err)
		return pipeline.ExitUsage
	}
	if report.Errors() > 0 {
		return pipeline.ExitCheck
	}
	return 0
}

// runUpdate installs the latest release. Usage: dbanondump update [--check] [--force]
func runUpdate(args []string) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	check := fs.Bool("check", false, "only say whether there is a newer version")
	force := fs.Bool("force", false, "install the latest release even if it is not newer")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return pipeline.ExitUsage
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := update.Run(ctx, update.Options{
		Check: *check, Force: *force, Version: version, Out: os.Stdout,
		Client: update.DefaultClient(os.Getenv), Executable: os.Executable, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
	})
	if err != nil {
		logf("ERROR: %v", err)
		return pipeline.ExitUpdate
	}
	return 0
}

// runSetup saves the personal preferences. Usage: dbanondump setup [--lang en|es]
func runSetup(args []string) int {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	lang := fs.String("lang", "", "language to save (en or es)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return pipeline.ExitUsage
	}
	err := setup.Run(setup.Options{Lang: *lang, Terminal: term.IsTerminal(int(os.Stdin.Fd())), In: os.Stdin, Out: os.Stdout, Getenv: os.Getenv})
	if err != nil && !errors.Is(err, setup.ErrNoTerminal) { // that one already printed what to do
		logf("ERROR: %v", err)
	}
	return setupExit(err)
}

// setupExit is the exit code of setup: 3 when the personal config.toml cannot be written, 2 for bad usage or
// when nothing was chosen.
func setupExit(err error) int {
	var we *setup.WriteError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &we):
		return pipeline.ExitConfig
	}
	return pipeline.ExitUsage
}

// runInit writes the starter files. Usage: dbanondump init [--force] [dir]
func runInit(args []string) int {
	dir, force := ".", false
	for _, a := range args {
		switch {
		case a == "--force" || a == "-f":
			force = true
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(os.Stderr, "unknown flag %q for init\n\n%s", a, usage)
			return pipeline.ExitUsage
		default:
			dir = a
		}
	}
	written, err := scaffold.Write(dir, force)
	if err != nil {
		logf("ERROR: %v", err)
		return pipeline.ExitUsage
	}
	for _, w := range written {
		logf("created %s", w)
	}
	logf("next: edit them, put the password in .env (DBANONDUMP_SOURCE_PASSWORD), then run:")
	logf("  dbanondump validate -c %s", filepath.Join(dir, "config.yaml"))
	logf("  dbanondump check    -c %s", filepath.Join(dir, "config.yaml"))
	logf("  dbanondump run      -c %s", filepath.Join(dir, "config.yaml"))
	return 0
}

func exitCode(err error) int {
	var ee *pipeline.ExitError
	if errors.As(err, &ee) {
		return ee.Code
	}
	return 1
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
