// Package doctor checks the environment of dbanondump without changing anything, and explains how to fix
// each problem.
package doctor

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"os/exec"

	kit "go.letkode.cl/cli-kit/doctor"
	"go.letkode.cl/dbanondump/internal/envfile"
	"go.letkode.cl/dbanondump/internal/msg"
)

// Deps are the things the checks need from the outside, so tests can replace them.
type Deps struct {
	Getenv    func(string) string
	Run       func(ctx context.Context, name string, args ...string) ([]byte, error)
	FreeBytes func(path string) (uint64, error)
	LoadEnv   func(dir string) ([]string, error) // merges the .env files of the project into the environment
	Open      func(driver, dsn string) (*sql.DB, error)
}

// DefaultDeps are the real ones.
func DefaultDeps() Deps {
	return Deps{
		Getenv: os.Getenv,
		Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			var stderr bytes.Buffer
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if err != nil { // the error text is what explains the failure
				out = append(out, stderr.Bytes()...)
			}
			return out, err
		},
		FreeBytes: freeBytes,
		LoadEnv:   envfile.Apply,
		Open:      sql.Open,
	}
}

// Options of Run.
type Options struct {
	ConfigPath string
	Offline    bool // skip everything that touches the source database
	Deps       Deps
}

func finding(r *kit.Report, status kit.Status, check, message, cause, fix string) {
	r.Add(kit.Finding{Check: check, Status: status, Message: message, Cause: cause, Fix: fix})
}

// Run does every check and returns what it found.
func Run(ctx context.Context, o Options) *kit.Report {
	r := &kit.Report{}
	checkDocker(ctx, o.Deps, r)
	if cfg := checkProject(o, r); cfg != nil {
		checkPassword(cfg, o.Deps, r)
		if !o.Offline && cfg.Source.DumpFile == "" {
			checkSource(ctx, cfg, o.Deps.Open, o.Deps.Getenv, r)
		}
	}
	return r
}

var _ = msg.T // the texts live in internal/msg
