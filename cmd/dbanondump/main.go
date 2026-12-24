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

func usage() string { return msg.T("usage") }

func main() {
	os.Exit(run(os.Args[1:]))
}

// logf writes the message of key (see internal/msg) to stderr; logLine writes a text that is already translated.
func logf(key string, a ...any) { logLine(msg.T(key, a...)) }

// lineLogger is what the pipeline logs with: each line (already translated) goes to stderr and, when there is
// one, to the run log. rl may be nil.
func lineLogger(rl *runlog.Log) func(format string, a ...any) {
	return func(format string, a ...any) {
		line := fmt.Sprintf(format, a...)
		logLine(line)
		rl.Logf("%s", line)
	}
}

func logLine(text string) { fmt.Fprintf(os.Stderr, "[dbanondump] %s\n", text) }

func run(args []string) int {
	lang, err := msg.Resolve(os.Getenv)
	msg.Init(lang)
	if err != nil {
		logf("main.userconfig_unreadable", err) // after Init, so it is in the language that was resolved
	}
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage())
		return pipeline.ExitUsage
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "-h", "--help", "help":
		fmt.Print(usage())
		return 0
	case "version", "--version":
		fmt.Println("dbanondump", version)
		return 0
	case "init":
		return runInit(rest)
	case "setup":
		return runSetup(rest)
	case "config":
		return runConfig(rest)
	case "update":
		return runUpdate(rest)
	case "doctor":
		return runDoctor(rest, os.Stdout, doctor.DefaultDeps())
	case "run", "check", "validate":
	default:
		fmt.Fprintf(os.Stderr, "%s\n\n%s", msg.T("main.unknown_command", cmd), usage())
		return pipeline.ExitUsage
	}

	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage()) }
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
		logf("main.write_needs_suggest")
		return pipeline.ExitUsage
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		logf("main.error", err)
		return pipeline.ExitUsage
	}
	if cmd == "validate" {
		if err := pipeline.Validate(cfg); err != nil {
			logf("main.error", err)
			return exitCode(err)
		}
		for _, w := range cfg.Warnings() {
			logf("main.warning", w)
		}
		logf("main.valid", cfgPath, cfg.Engine, len(cfg.Rules), len(cfg.Funcs))
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// the driver logs every failed connection attempt while the temporary database boots: never useful
	_ = mysqldriver.SetLogger(log.New(io.Discard, "", 0))

	// run log: logs/<command>-<datetime>.log with everything printed here, the error and the durations
	var rl *runlog.Log
	dir := cfg.LogDir()
	if logDir != "" {
		dir = logDir
	}
	if !noLog && dir != "" {
		var err error
		rl, err = runlog.Open(dir, cmd, time.Now(), "dbanondump "+version+" "+cmd+" "+strings.Join(rest, " "))
		if err != nil {
			logf("main.runlog_open", dir, err)
		} else {
			rl.SetSecrets(func() []string { return []string{os.Getenv(cfg.Source.PasswordEnv)} })
			if err := runlog.Prune(dir, cfg.Logs.Keep); err != nil {
				logf("main.runlog_prune", dir, err)
			}
		}
	}
	lg := lineLogger(rl)

	opts := pipeline.Options{
		Tables: split(tables), Exclude: split(exclude), FromDump: fromDump, Output: output,
		Parallel: parallel, Keep: keep, Strict: strict, CheckOnly: cmd == "check", Log: lg, Phase: rl.Phase,
		Verbose: verbose, Suggest: suggestCols, Write: writeCols, AllowEmpty: allowEmpty, SchemaOnly: split(schemaOnly),
	}
	code := 0
	runErr := pipeline.Run(ctx, cfg, opts)
	if runErr != nil {
		lg("%s", msg.T("main.error", runErr))
		code = exitCode(runErr)
	}
	rl.Close(code, runErr)
	if rl != nil {
		logf("main.log_path", rl.Path())
	}
	return code
}

// runDoctor checks the environment. Usage: dbanondump doctor [-c FILE] [--offline] [--json]
func runDoctor(args []string, out io.Writer, deps doctor.Deps) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage()) }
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
		logf("main.error", err)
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
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage()) }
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
		logf("main.error", err)
		return pipeline.ExitUpdate
	}
	return 0
}

// runSetup saves the personal preferences. Usage: dbanondump setup [--lang en|es]
func runSetup(args []string) int {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage()) }
	lang := fs.String("lang", "", "language to save (en or es)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return pipeline.ExitUsage
	}
	err := setup.Run(setup.Options{Lang: *lang, Terminal: term.IsTerminal(int(os.Stdin.Fd())), In: os.Stdin, Out: os.Stdout, Err: os.Stderr, Getenv: os.Getenv})
	if err != nil && !errors.Is(err, setup.ErrNoTerminal) { // that one already printed what to do
		logf("main.error", err)
	}
	return setupExit(err)
}

// runConfig changes one setting of the personal config.toml. Usage: dbanondump config set ui.language en|es
// Only ui.language exists; it saves the same way as setup --lang.
func runConfig(args []string) int {
	if len(args) != 3 || args[0] != "set" {
		logf("config.usage")
		return pipeline.ExitUsage
	}
	if args[1] != "ui.language" {
		logf("config.only_language", args[1])
		return pipeline.ExitUsage
	}
	err := setup.Run(setup.Options{Lang: args[2], Out: os.Stdout, Err: os.Stderr, Getenv: os.Getenv})
	if err != nil {
		logf("main.error", err)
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
			fmt.Fprintf(os.Stderr, "%s\n\n%s", msg.T("main.unknown_flag", a), usage())
			return pipeline.ExitUsage
		default:
			dir = a
		}
	}
	written, err := scaffold.Write(dir, force, msg.Lang())
	if err != nil {
		logf("main.error", err)
		return pipeline.ExitUsage
	}
	for _, w := range written {
		logf("main.created", w)
	}
	logf("main.next")
	logf("main.next_validate", filepath.Join(dir, "config.yaml"))
	logf("main.next_check", filepath.Join(dir, "config.yaml"))
	logf("main.next_run", filepath.Join(dir, "config.yaml"))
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
